// honeypot.go implements the SSH trap lifecycle and isolated fake shell.
// It never executes client commands and coordinates all connection goroutines.
package main

import (
	"fmt"
	"io"
	"log"
	"math/rand"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

// Trap owns one accepted connection and its bounded SSH session resources.
type Trap struct {
	Connection     net.Conn
	Mode           ServerMode
	Signer         ssh.Signer
	Logger         BanLogger
	state          *trapState
	Timeouts       LifecycleTimeouts
	AuthDelay      func() time.Duration
	ChannelDelay   func() time.Duration
	CommandLogPath string
}

// trapState serializes counters and waits for shell workers during shutdown.
type trapState struct {
	mu           sync.Mutex
	authCount    int
	channelCount int
	sessionWG    sync.WaitGroup
}

func (trap Trap) HandleConnection() error {
	// Apply handshake/session deadlines and wait for every worker before return.
	if trap.state == nil {
		trap.state = &trapState{}
	}
	if trap.Timeouts.Handshake == 0 {
		trap.Timeouts = productionTimeouts()
	}
	if err := trap.Connection.SetDeadline(time.Now().Add(trap.Timeouts.Handshake)); err != nil {
		return fmt.Errorf("cannot set handshake deadline: %w", err)
	}

	config := trap.buildSSHConfig()
	sshConnection, channels, requests, err := ssh.NewServerConn(trap.Connection, config)

	if err != nil {
		return trap.handleFailedHandshake()
	}

	requestsDone := make(chan struct{})
	go func() {
		ssh.DiscardRequests(requests)
		close(requestsDone)
	}()
	if err := trap.Connection.SetDeadline(time.Now().Add(trap.Timeouts.Inactivity)); err != nil {
		return fmt.Errorf("cannot set session deadline: %w", err)
	}
	sessionDone := make(chan struct{})
	timerDone := make(chan struct{})
	go func() {
		defer close(timerDone)
		timer := time.NewTimer(trap.Timeouts.Maximum)
		defer timer.Stop()
		select {
		case <-timer.C:
			trap.Connection.Close()
		case <-sessionDone:
		}
	}()
	err = trap.processChannels(channels, sshConnection)
	_ = trap.Connection.Close()
	close(sessionDone)
	<-timerDone
	<-requestsDone
	return err
}

func (trap Trap) buildSSHConfig() *ssh.ServerConfig {
	// Configure password behavior and the hard authentication-attempt limit.
	config := &ssh.ServerConfig{
		ServerVersion:    "SSH-2.0-OpenSSH_8.4p1 Debian-5",
		PasswordCallback: trap.verifyPassword,
		MaxAuthTries:     maxAuthAttempts,
	}
	config.AddHostKey(trap.Signer)
	return config
}

func (trap Trap) verifyPassword(meta ssh.ConnMetadata, password []byte) (*ssh.Permissions, error) {
	// Count attempts without logging password bytes; fake authentication is mode-dependent.
	if trap.state == nil {
		trap.state = &trapState{}
	}
	trap.state.mu.Lock()
	trap.state.authCount++
	attempt := trap.state.authCount
	trap.state.mu.Unlock()
	trap.logLoginAttempt(meta)
	if attempt > maxAuthAttempts {
		return nil, fmt.Errorf("authentication attempt limit exceeded")
	}
	delay := trap.AuthDelay
	if delay == nil {
		delay = func() time.Duration {
			return time.Duration(800+rand.Intn(1200)) * time.Millisecond
		}
	}
	time.Sleep(delay())

	if trap.Mode >= FakeShellMode {
		return nil, nil
	}
	return nil, fmt.Errorf("permission denied")
}

func (trap Trap) logLoginAttempt(meta ssh.ConnMetadata) {
	clientIP := IPAddress{Address: meta.RemoteAddr()}.ExtractIP()
	log.Printf("[LOG] user: %s ip: %s", sanitizeLogField(meta.User(), maxUsernameLogLength), clientIP)
}

func (trap Trap) handleFailedHandshake() error {
	// Failed negotiation records the applicable validated ban event.
	clientIP := IPAddress{Address: trap.Connection.RemoteAddr()}.ExtractIP()
	trap.Ban(clientIP, fmt.Sprintf("IP: %s ban event requested", clientIP))
	return fmt.Errorf("IP connection: %s not completed or cut off", clientIP)
}

func (trap Trap) Ban(ip net.IP, messages string) {
	// Delegate event storage to the logger; Fail2Ban, not the honeypot, blocks IPs.
	if err := trap.Logger.RegisterBan(ip); err != nil {
		log.Printf("ban event failed: %v", err)
		return
	}
	log.Printf("ban event recorded: %s", sanitizeLogField(messages, maxLogFieldLength))
}

func (trap Trap) processChannels(channels <-chan ssh.NewChannel, sshConnection *ssh.ServerConn) error {
	// Drain SSH channels while coordinating shell workers and the no-shell timeout.
	waitDone := make(chan error, 1)
	go func() { waitDone <- sshConnection.Wait() }()
	timeout := time.NewTimer(2 * time.Second)
	defer timeout.Stop()
	for {
		select {
		case channel, ok := <-channels:
			if !ok {
				err := <-waitDone
				trap.state.sessionWG.Wait()
				return err
			}
			trap.handleSingleChannel(channel, sshConnection.User())
			if !timeout.Stop() {
				select {
				case <-timeout.C:
				default:
				}
			}
		case err := <-waitDone:
			trap.state.sessionWG.Wait()
			return err
		case <-timeout.C:
			clientIP := IPAddress{Address: trap.Connection.RemoteAddr()}.ExtractIP()
			trap.Connection.Close()
			trap.Ban(clientIP, fmt.Sprintf("IP: %s authenticated without shell", clientIP))
			return fmt.Errorf("connection closed: authenticated without shell (%s)", clientIP)
		}
	}
}

func (trap Trap) handleSingleChannel(newChannel ssh.NewChannel, user string) {
	// Accept only one session channel and start at most one fake shell worker.
	if newChannel.ChannelType() != "session" {
		newChannel.Reject(ssh.UnknownChannelType, "unknown channel")
		return
	}
	trap.state.mu.Lock()
	trap.state.channelCount++
	channelCount := trap.state.channelCount
	trap.state.mu.Unlock()
	if channelCount > maxSessionChannels {
		newChannel.Reject(ssh.ResourceShortage, "session channel limit reached")
		return
	}

	channel, requests, err := newChannel.Accept()
	if err != nil {
		return
	}

	delay := trap.ChannelDelay
	if delay == nil {
		delay = func() time.Duration {
			return time.Duration(1+rand.Intn(3)) * time.Second
		}
	}
	time.Sleep(delay())
	if trap.Mode < FakeShellMode {
		channel.Close()
		return
	}

	shell := TerminalSession{
		Channel:        channel,
		User:           user,
		Mode:           trap.Mode,
		ClientIP:       IPAddress{Address: trap.Connection.RemoteAddr()},
		Logger:         trap.Logger,
		Connection:     trap.Connection,
		Inactivity:     trap.Timeouts.Inactivity,
		CommandLogPath: trap.CommandLogPath,
	}
	trap.state.sessionWG.Add(1)
	go func() {
		defer trap.state.sessionWG.Done()
		shell.Start(requests)
	}()
}

// TerminalSession owns one SSH session channel and serializes shell requests.
type TerminalSession struct {
	Channel        ssh.Channel
	User           string
	Mode           ServerMode
	ClientIP       IPAddress
	Logger         BanLogger
	Connection     net.Conn
	Inactivity     time.Duration
	CommandLogPath string
	shellStarted   bool
	shellMu        sync.Mutex
	shellDone      chan struct{}
}

func (session *TerminalSession) Start(requests <-chan *ssh.Request) {
	// Drain requests, close the channel, and wait for the shell emulator to finish.
	for request := range requests {
		session.handleRequestType(request)
	}
	session.Channel.Close()
	session.shellMu.Lock()
	shellDone := session.shellDone
	session.shellMu.Unlock()
	if shellDone != nil {
		<-shellDone
	}
}

func (session *TerminalSession) handleRequestType(request *ssh.Request) {
	// Permit one shell request and reject repeats or unsupported request types.
	switch request.Type {
	case "shell":
		session.shellMu.Lock()
		if session.shellStarted {
			session.shellMu.Unlock()
			request.Reply(false, nil)
			return
		}
		session.shellStarted = true
		session.shellDone = make(chan struct{})
		shellDone := session.shellDone
		session.shellMu.Unlock()
		request.Reply(true, nil)
		emulator := ShellEmulator{
			Channel:        session.Channel,
			User:           session.User,
			Mode:           session.Mode,
			ClientIP:       session.ClientIP,
			Logger:         session.Logger,
			Connection:     session.Connection,
			Inactivity:     session.Inactivity,
			CommandLogPath: session.CommandLogPath,
		}
		go func() {
			defer close(shellDone)
			emulator.Loop()
		}()
	case "pty-req":
		request.Reply(true, nil)
	default:
		request.Reply(false, nil)
	}
}

// ShellEmulator provides a bounded, non-executing interactive fiction shell.
type ShellEmulator struct {
	Channel        ssh.Channel
	Connection     net.Conn
	Inactivity     time.Duration
	User           string
	Mode           ServerMode
	ClientIP       IPAddress
	Logger         BanLogger
	CommandLogPath string
	CommandBuffer  []byte
}

func (emulator *ShellEmulator) Loop() {
	// Refresh inactivity deadlines per read; termination records the shell ban event.
	emulator.wellcome()
	emulator.writePrompt()

	buffer := make([]byte, 1024)

	for {
		inactivity := emulator.Inactivity
		if inactivity == 0 {
			inactivity = sessionInactivity
		}
		if err := emulator.Connection.SetDeadline(time.Now().Add(inactivity)); err != nil {
			return
		}
		bytesRead, err := emulator.Channel.Read(buffer)
		if err != nil {
			break
		}
		if emulator.processInputBuffer(buffer, bytesRead) {
			break
		}
	}
	emulator.banAndDisconnect()
}

func (emulator *ShellEmulator) processInputBuffer(buffer []byte, bytesRead int) bool {
	// Process only the bytes read from SSH, preserving the command-size bound.
	for index := 0; index < bytesRead; index++ {
		byteVal := buffer[index]
		if emulator.handleSingleByte(byteVal) {
			return true
		}
	}
	return false
}

func (emulator *ShellEmulator) handleSingleByte(byteVal byte) bool {
	// Handle control input and reject commands exceeding maxCommandBuffer.
	if byteVal == 3 {
		emulator.Channel.Close()
		return true
	}

	if byteVal == '\r' || byteVal == '\n' {
		emulator.executeCommand()
		return false
	}

	if byteVal == 127 || byteVal == 8 {
		emulator.handleBackspace()
		return false
	}

	if len(emulator.CommandBuffer) >= maxCommandBuffer {
		emulator.Channel.Write([]byte("\r\ncommand too long.\r\n"))
		return true
	}
	emulator.CommandBuffer = append(emulator.CommandBuffer, byteVal)
	emulator.Channel.Write([]byte{byteVal})
	return false
}

func (emulator *ShellEmulator) executeCommand() {
	// Clear the bounded buffer before generating a synthetic response.
	commandLine := strings.TrimSpace(string(emulator.CommandBuffer))
	emulator.CommandBuffer = nil

	response := emulator.generateResponse(commandLine)
	emulator.Channel.Write([]byte(response))
	emulator.writePrompt()
}

const defaultCommandLogPath = "/var/log/melisis-hd/commands.log"

func (emulator *ShellEmulator) CommandLogger(command string) error {
	commandLogMu.Lock()
	defer commandLogMu.Unlock()

	path := emulator.CommandLogPath
	if path == "" {
		path = defaultCommandLogPath
	}
	fileLog, err := openExistingRegularFile(path, os.O_APPEND|os.O_WRONLY)
	if err != nil {
		return fmt.Errorf("cannot open command log: %w", err)
	}

	defer fileLog.Close()

	termlog := io.MultiWriter(fileLog, os.Stdout)

	record := fmt.Sprintf("IP address: %s used the command: %s\n",
		emulator.ClientIP.ExtractIP(), sanitizeLogField(command, maxCommandLogLength))
	logger := log.New(termlog, "", log.LstdFlags)
	if err := logger.Output(2, strings.TrimSuffix(record, "\n")); err != nil {
		return fmt.Errorf("cannot write command log: %w", err)
	}
	return nil
}

const (
	maxUsernameLogLength = 128
	maxCommandLogLength  = 512
	maxLogFieldLength    = 256
)

var commandLogMu sync.Mutex

func sanitizeLogField(value string, maxLength int) string {
	if maxLength < 2 {
		return strconv.Quote("")
	}
	if len(value) > maxLength {
		value = value[:maxLength]
	}
	quoted := strconv.Quote(value)
	for len(quoted) > maxLength && len(value) > 0 {
		value = value[:len(value)-1]
		quoted = strconv.Quote(value)
	}
	return quoted
}

func (emulator *ShellEmulator) generateResponse(commandLine string) string {
	if err := emulator.CommandLogger(commandLine); err != nil {
		log.Printf("command log failure: %v", err)
	}
	switch commandLine {
	case "help":
		return "\r\nThe help command was blocked in this installation; please read the manual on the Supla kernel website.\r\n"
	default:
		return fmt.Sprintf("\r\nbash: %s command not found.\r\n", commandLine)
	}
}

func (emulator *ShellEmulator) handleBackspace() {
	if len(emulator.CommandBuffer) > 0 {
		emulator.CommandBuffer = emulator.CommandBuffer[:len(emulator.CommandBuffer)-1]
		emulator.Channel.Write([]byte("\b \b"))
	}
}
func (emulator *ShellEmulator) wellcome() {
	banner := "\r\nkernel supla 3.0\r\nsupla is an operating system created and developed by zk.\r\nto learn about using the command: help\r\n"

	emulator.Channel.Write([]byte(banner))
}

func (emulator *ShellEmulator) writePrompt() {
	prompt := fmt.Sprintf("%s@server:~# ", emulator.User)
	emulator.Channel.Write([]byte(prompt))
}

func (emulator *ShellEmulator) banAndDisconnect() {
	targetIP := emulator.ClientIP.ExtractIP()
	if err := emulator.Logger.RegisterBan(targetIP); err != nil {
		log.Printf("ban event failure: %v", err)
		return
	}
	log.Printf("ban event recorded for ip: %s (disconnect)", targetIP)
}
