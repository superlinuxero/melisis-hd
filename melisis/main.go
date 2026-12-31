// main.go validates identity/configuration and owns listener admission.
// Privileged firewall administration remains an external Fail2Ban concern.
package main

import (
	"crypto/rand"
	"crypto/rsa"
	"fmt"
	"log"
	"net"
	"os"
	"strconv"
	"strings"

	"github.com/fatih/color"
	"golang.org/x/crypto/ssh"
	"gopkg.in/ini.v1"
)

// Configuration contains only administrator-supplied bind and mode settings.
type Configuration struct {
	Path        string
	Filename    string
	BindIP      string
	Port        int
	RunningMode ServerMode
}

// ServerApp groups validated runtime state and shared admission controls.
type ServerApp struct {
	Config           Configuration
	Logger           BanLogger
	ShellCommandsLog string
	Messages         SystemMessages
	Signer           ssh.Signer
	Limiter          *ConnectionLimiter
}

func main() {
	if err := ensureNonRoot(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	app, err := initializeApp()
	if err != nil {
		app.printFatalError(err)
		os.Exit(1)
	}

	if err := app.Start(); err != nil {
		app.printFatalError(err)
		os.Exit(1)
	}
}

func initializeApp() (ServerApp, error) {
	app := ServerApp{
		Config: Configuration{
			Path:     "/etc/melisis-hd",
			Filename: "melisis.conf",
		},
		Logger: BanLogger{
			FilePath: "/var/log/melisis-hd/ban.log",
		},
		ShellCommandsLog: "/var/log/melisis-hd/commands.log",
		Messages:         NewSystemMessages(),
		Limiter:          NewConnectionLimiter(),
	}

	signer, err := app.generateKeys()
	if err != nil {
		return app, err
	}
	app.Signer = signer

	return app, nil
}

func ensureNonRoot() error {
	// Reject both real and effective UID 0 before opening runtime resources.
	return validateIdentity(os.Getuid(), os.Geteuid())
}

func validateIdentity(realUID, effectiveUID int) error {
	// Testing both IDs prevents privilege transitions from bypassing the guard.
	if realUID == 0 || effectiveUID == 0 {
		return fmt.Errorf("Melisis refuses to run as root (real UID: %d, effective UID: %d)", realUID, effectiveUID)
	}
	return nil
}

func (app *ServerApp) generateKeys() (ssh.Signer, error) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, err
	}
	return ssh.NewSignerFromKey(key)
}

func (app *ServerApp) Start() error {
	for {
		err := app.loadConfig()
		if err != nil {
			return err
		}

		app.startListening()
	}
}

func (app *ServerApp) loadConfig() error {
	// Read an existing regular file and fail closed on missing or invalid values.
	fullPath := fmt.Sprintf("%s/%s", app.Config.Path, app.Config.Filename)
	configFile, err := openExistingRegularFile(fullPath, os.O_RDONLY)
	if err != nil {
		return fmt.Errorf("cannot load configuration %q: %w", fullPath, err)
	}
	defer configFile.Close()
	data, err := ini.Load(configFile)
	if err != nil {
		return fmt.Errorf("cannot parse configuration %q: %w", fullPath, err)
	}

	conf := data.Section("conf")
	if !conf.HasKey("ip") {
		return fmt.Errorf("invalid configuration: missing conf.ip")
	}
	app.Config.BindIP = conf.Key("ip").String()
	if app.Config.BindIP == "" || net.ParseIP(app.Config.BindIP) == nil {
		return fmt.Errorf("invalid configuration: conf.ip %q is not a valid IP address", app.Config.BindIP)
	}

	if !conf.HasKey("port") {
		return fmt.Errorf("invalid configuration: missing conf.port")
	}
	portValue := strings.TrimSpace(conf.Key("port").String())
	if portValue == "" {
		return fmt.Errorf("invalid configuration: conf.port is empty")
	}
	port, err := strconv.Atoi(portValue)
	if err != nil || port < 1 || port > 65535 {
		return fmt.Errorf("invalid configuration: conf.port %q must be an integer from 1 to 65535", portValue)
	}
	app.Config.Port = port

	if !conf.HasKey("mode") {
		return fmt.Errorf("invalid configuration: missing conf.mode")
	}
	modeValue := strings.TrimSpace(conf.Key("mode").String())
	if modeValue == "" {
		return fmt.Errorf("invalid configuration: conf.mode is empty")
	}
	mode, err := strconv.Atoi(modeValue)
	if err != nil {
		return fmt.Errorf("invalid configuration: conf.mode %q is not an integer", modeValue)
	}
	app.Config.RunningMode = ServerMode(mode)
	if err := validateServerMode(app.Config.RunningMode); err != nil {
		return fmt.Errorf("invalid configuration: %w", err)
	}
	return nil
}

func (app *ServerApp) startListening() {
	address := net.JoinHostPort(app.Config.BindIP, strconv.Itoa(app.Config.Port))
	listener, err := net.Listen("tcp", address)

	if err != nil {
		app.printFatalError(err)
		os.Exit(1)
	}
	defer listener.Close()

	app.printStartupBanner(address)
	app.acceptConnections(listener)
}

func (app *ServerApp) acceptConnections(listener net.Listener) {
	for {
		connection, err := listener.Accept()
		if err != nil {
			color.Set(color.FgRed)
			log.Println("Connection refused.")
			color.Unset()
			continue
		}

		app.routeConnection(connection)
	}
}

func (app *ServerApp) routeConnection(connection net.Conn) {
	// Admit before spawning work; release the slot after all connection work ends.
	sourceIP, admitted := app.Limiter.Admit(connection.RemoteAddr())
	if !admitted {
		connection.Close()
		return
	}
	if app.Config.RunningMode == HighProtection {
		shield := Shield{Connection: connection, Logger: app.Logger}
		go func() {
			defer app.Limiter.Release(sourceIP)
			shield.Activate()
		}()
		return
	}

	trap := Trap{
		Connection:     connection,
		Mode:           app.Config.RunningMode,
		Signer:         app.Signer,
		Logger:         app.Logger,
		CommandLogPath: app.ShellCommandsLog,
	}

	go func() {
		defer app.Limiter.Release(sourceIP)
		err := trap.HandleConnection()
		if err != nil {
			log.Println(err)
		}
	}()
}

func (app *ServerApp) printStartupBanner(address string) {
	color.Set(color.FgGreen)
	log.Println(app.Messages.GetMessage(app.Config.RunningMode))
	color.Set(color.FgYellow)
	log.Printf("running on IP: %s\n", address)
	color.Unset()
}

func (app *ServerApp) printFatalError(err error) {
	color.Set(color.FgRed)
	log.Println(err)
	color.Unset()
}

func (app *ServerApp) handleConfigError(err error) {
	log.Printf("configuration error: %v", err)
}
