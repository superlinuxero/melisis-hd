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

	"github.com/fatih/color"
	"golang.org/x/crypto/ssh"
)

type Trap struct {
	Connection net.Conn
	Mode       ServerMode
	Signer     ssh.Signer
	Logger     BanLogger
}

func (trap Trap) HandleConnection() error {
	defer trap.Connection.Close()

	config := trap.buildSSHConfig()
	sshConnection, channels, requests, err := ssh.NewServerConn(trap.Connection, config)

	if err != nil {
		return trap.handleFailedHandshake()
	}

	go ssh.DiscardRequests(requests)
	return trap.processChannels(channels, sshConnection.User())
}

func (trap Trap) buildSSHConfig() *ssh.ServerConfig {
	config := &ssh.ServerConfig{
		ServerVersion:    "SSH-2.0-OpenSSH_8.4p1 Debian-5",
		PasswordCallback: trap.verifyPassword,
	}
	config.AddHostKey(trap.Signer)
	return config
}

func (trap Trap) verifyPassword(meta ssh.ConnMetadata, password []byte) (*ssh.Permissions, error) {
	trap.logLoginAttempt(meta)
	time.Sleep(time.Duration(800+rand.Intn(1200)) * time.Millisecond)

	if trap.Mode >= FakeShellMode {
		return nil, nil
	}
	return nil, fmt.Errorf("permission denied")
}

func (trap Trap) logLoginAttempt(meta ssh.ConnMetadata) {
	clientIP := IPAddress{Address: meta.RemoteAddr()}.ExtractIP()
	color.Set(color.FgHiYellow)
	log.Printf("[LOG] user: %s ip: %s", sanitizeLogField(meta.User(), maxUsernameLogLength), clientIP)
	color.Unset()
}

func (trap Trap) handleFailedHandshake() error {
	clientIP := IPAddress{Address: trap.Connection.RemoteAddr()}.ExtractIP()
	trap.Ban(clientIP, fmt.Sprintf("IP: %s successfully blocked", clientIP))
	return fmt.Errorf("IP connection: %s not completed or cut off", clientIP)
}

func (trap Trap) Ban(ip net.IP, messages string) {
	if err := trap.Logger.RegisterBan(ip); err != nil {
		log.Printf("ban event failed: %v", err)
		return
	}
	color.Set(color.FgWhite, color.Bold)
	color.BgRGB(100, 0, 0).Println("ban event recorded:", sanitizeLogField(messages, maxLogFieldLength))
	color.Unset()
}

func (trap Trap) processChannels(channels <-chan ssh.NewChannel, user string) error {
	timeout := time.NewTimer(2 * time.Second)
	hasSession := false
	defer timeout.Stop()

	select {
	case channel, ok := <-channels:
		if !ok {
			clientIP := IPAddress{Address: trap.Connection.RemoteAddr()}.ExtractIP()
			trap.Connection.Close()
			trap.Ban(clientIP, fmt.Sprintf("IP: %s authenticated then disconnected", clientIP))
			return fmt.Errorf("connection closed: authenticated but did not conclude (%s)", clientIP)
		}
		hasSession = true
		trap.handleSingleChannel(channel, user)
		select {}
	case <-timeout.C:
		if !hasSession {
			clientIP := IPAddress{Address: trap.Connection.RemoteAddr()}.ExtractIP()
			trap.Connection.Close()
			trap.Ban(clientIP, fmt.Sprintf("IP: %s successfully No-shell", clientIP))
			return fmt.Errorf("connection closed: authenticated without shell (%s)", clientIP)
		}
	}
	return nil
}

func (trap Trap) handleSingleChannel(newChannel ssh.NewChannel, user string) {
	if newChannel.ChannelType() != "session" {
		newChannel.Reject(ssh.UnknownChannelType, "unknown channel")
		return
	}

	channel, requests, err := newChannel.Accept()
	if err != nil {
		return
	}

	time.Sleep(time.Duration(1+rand.Intn(3)) * time.Second)
	if trap.Mode < FakeShellMode {
		channel.Close()
		return
	}

	shell := TerminalSession{
		Channel:  channel,
		User:     user,
		Mode:     trap.Mode,
		ClientIP: IPAddress{Address: trap.Connection.RemoteAddr()},
		Logger:   trap.Logger,
	}
	go shell.Start(requests)
}

type TerminalSession struct {
	Channel  ssh.Channel
	User     string
	Mode     ServerMode
	ClientIP IPAddress
	Logger   BanLogger
}

func (session TerminalSession) Start(requests <-chan *ssh.Request) {
	defer session.Channel.Close()

	for request := range requests {
		session.handleRequestType(request)
	}
}

func (session TerminalSession) handleRequestType(request *ssh.Request) {
	switch request.Type {
	case "shell":
		request.Reply(true, nil)
		emulator := ShellEmulator{
			Channel:  session.Channel,
			User:     session.User,
			Mode:     session.Mode,
			ClientIP: session.ClientIP,
			Logger:   session.Logger,
		}
		go emulator.Loop()
	case "pty-req":
		request.Reply(true, nil)
	default:
		request.Reply(false, nil)
	}
}

type ShellEmulator struct {
	Channel        ssh.Channel
	User           string
	Mode           ServerMode
	ClientIP       IPAddress
	Logger         BanLogger
	CommandLogPath string
	CommandBuffer  []byte
}

func (emulator *ShellEmulator) Loop() {
	emulator.wellcome()
	emulator.writePrompt()

	buffer := make([]byte, 1024)

	timeout := time.NewTimer(60 * time.Second)
	done := make(chan struct{})

	defer close(done)
	defer timeout.Stop()

	go func() {
		select {
		case <-timeout.C:
			emulator.Channel.Write([]byte("\r\nconnection timeout.\r\n"))
			emulator.Channel.Close()
		case <-done:
			return
		}
	}()

	for {
		bytesRead, err := emulator.Channel.Read(buffer)
		if err != nil {
			break
		}
		if !timeout.Stop() {
			select {
			case <-timeout.C:
			default:
			}
		}
		timeout.Reset(60 * time.Second)
		if emulator.processInputBuffer(buffer, bytesRead) {
			break
		}
	}
	emulator.banAndDisconnect()
}

func (emulator *ShellEmulator) processInputBuffer(buffer []byte, bytesRead int) bool {
	for index := 0; index < bytesRead; index++ {
		byteVal := buffer[index]
		if emulator.handleSingleByte(byteVal) {
			return true
		}
	}
	return false
}

func (emulator *ShellEmulator) handleSingleByte(byteVal byte) bool {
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

	emulator.CommandBuffer = append(emulator.CommandBuffer, byteVal)
	emulator.Channel.Write([]byte{byteVal})
	return false
}

func (emulator *ShellEmulator) executeCommand() {
	commandLine := strings.TrimSpace(string(emulator.CommandBuffer))
	emulator.CommandBuffer = nil

	response := emulator.generateResponse(commandLine)
	emulator.Channel.Write([]byte(response))
	emulator.writePrompt()
}

const defaultCommandLogPath = "/var/log/MelisisCommandsLog.txt"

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
	color.Set(color.FgMagenta)
	defer color.Unset()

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
	color.Set(color.FgWhite, color.Bold)
	color.BgRGB(100, 0, 0).Printf("ban event recorded for ip: %s (disconnect)", targetIP)
	color.Unset()
	fmt.Printf("\n")
}
