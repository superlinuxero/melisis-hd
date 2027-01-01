// ssh_integration_test.go uses loopback SSH clients to test lifecycle limits.
// Production timeouts are shortened only through injected test values.
package main

import (
	"crypto/rand"
	"crypto/rsa"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

func testSSHSigner(t *testing.T) ssh.Signer {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return signer
}

func startIntegrationTrap(t *testing.T, mode ServerMode, timeouts LifecycleTimeouts) (net.Listener, <-chan struct{}, string, *trapState) {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		if errors.Is(err, syscall.EPERM) {
			t.Skipf("loopback listeners are unavailable in this sandbox: %v", err)
		}
		t.Fatal(err)
	}
	dir := t.TempDir()
	logPath := filepath.Join(dir, "ban.log")
	if err := os.WriteFile(logPath, nil, 0600); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	var accepted net.Conn
	var acceptedMu sync.Mutex
	signer := testSSHSigner(t)
	state := &trapState{}
	t.Cleanup(func() {
		_ = listener.Close()
		acceptedMu.Lock()
		if accepted != nil {
			_ = accepted.Close()
		}
		acceptedMu.Unlock()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Errorf("integration handler did not clean up")
		}
	})
	go func() {
		connection, err := listener.Accept()
		if err != nil {
			close(done)
			return
		}
		acceptedMu.Lock()
		accepted = connection
		acceptedMu.Unlock()
		if mode == HighProtection {
			_ = (Shield{Connection: connection, Logger: BanLogger{FilePath: logPath}}).Activate()
			close(done)
			return
		}
		trap := Trap{
			Connection:     connection,
			Mode:           mode,
			Signer:         signer,
			Logger:         BanLogger{FilePath: logPath},
			Timeouts:       timeouts,
			AuthDelay:      func() time.Duration { return 0 },
			ChannelDelay:   func() time.Duration { return 0 },
			CommandLogPath: filepath.Join(filepath.Dir(logPath), "commands.log"),
			state:          state,
		}
		_ = os.WriteFile(trap.CommandLogPath, nil, 0600)
		_ = trap.HandleConnection()
		close(done)
	}()
	return listener, done, logPath, state
}

func integrationTimeouts() LifecycleTimeouts {
	return LifecycleTimeouts{
		Handshake:  100 * time.Millisecond,
		Inactivity: 150 * time.Millisecond,
		Maximum:    300 * time.Millisecond,
	}
}

func integrationClientConfig() *ssh.ClientConfig {
	return &ssh.ClientConfig{
		User:            "synthetic-user",
		Auth:            []ssh.AuthMethod{ssh.Password("synthetic-password")},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         time.Second,
	}
}

func authenticationLimitClientConfig() *ssh.ClientConfig {
	config := integrationClientConfig()
	config.Auth = []ssh.AuthMethod{
		ssh.RetryableAuthMethod(ssh.Password("synthetic-password"), 4),
	}
	return config
}

func TestSSHIntegrationHandshakeTimeout(t *testing.T) {
	listener, done, _, _ := startIntegrationTrap(t, FakeSSH, integrationTimeouts())
	defer listener.Close()
	connection, err := net.DialTimeout("tcp4", listener.Addr().String(), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("handshake handler did not terminate")
	}
}

func TestSSHIntegrationAuthenticationLimitConfigured(t *testing.T) {
	listener, done, _, state := startIntegrationTrap(t, FakeSSH, integrationTimeouts())
	defer listener.Close()
	connection, err := ssh.Dial("tcp4", listener.Addr().String(), authenticationLimitClientConfig())
	if err == nil {
		connection.Close()
		t.Fatal("authentication unexpectedly succeeded")
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("authentication handler did not terminate")
	}
	state.mu.Lock()
	attempts := state.authCount
	state.mu.Unlock()
	if attempts != maxAuthAttempts {
		t.Fatalf("authentication attempts=%d, want %d", attempts, maxAuthAttempts)
	}
	if got := (Trap{Signer: testSSHSigner(t)}).buildSSHConfig().MaxAuthTries; got != maxAuthAttempts {
		t.Fatalf("MaxAuthTries=%d, want %d", got, maxAuthAttempts)
	}
}

func dialIntegrationSSH(t *testing.T, mode ServerMode, timeouts LifecycleTimeouts) (*ssh.Client, <-chan struct{}, net.Listener, string) {
	t.Helper()
	listener, done, logPath, _ := startIntegrationTrap(t, mode, timeouts)
	client, err := ssh.Dial("tcp4", listener.Addr().String(), integrationClientConfig())
	if err != nil {
		listener.Close()
		t.Fatalf("SSH dial: %v", err)
	}
	return client, done, listener, logPath
}

func TestSSHIntegrationInactivityTimeout(t *testing.T) {
	client, done, listener, _ := dialIntegrationSSH(t, FakeShellMode, integrationTimeouts())
	defer listener.Close()
	defer client.Close()
	session, err := client.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if err := session.Shell(); err != nil {
		t.Fatal(err)
	}
	if err := session.Wait(); err == nil {
		t.Fatal("inactive session did not close")
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("inactive connection handler did not terminate")
	}
}

func TestSSHIntegrationAbsoluteTimeoutDespiteActivity(t *testing.T) {
	timeouts := integrationTimeouts()
	client, done, listener, _ := dialIntegrationSSH(t, FakeShellMode, timeouts)
	defer listener.Close()
	defer client.Close()
	session, err := client.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	stdin, err := session.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := session.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := session.Shell(); err != nil {
		t.Fatal(err)
	}
	go func() { _, _ = io.Copy(io.Discard, stdout) }()
	started := time.Now()
	expired := false
	for time.Since(started) < timeouts.Maximum+150*time.Millisecond {
		_, _ = stdin.Write([]byte("x"))
		time.Sleep(10 * time.Millisecond)
		select {
		case <-done:
			expired = true
		default:
		}
		if expired {
			break
		}
	}
	if !expired {
		t.Fatal("absolute session timeout was extended by activity")
	}
	if elapsed := time.Since(started); elapsed < timeouts.Maximum-75*time.Millisecond {
		t.Fatalf("session expired too early after %s", elapsed)
	}
}

func TestSSHIntegrationAdditionalChannelAndRepeatedShellRejected(t *testing.T) {
	client, done, listener, _ := dialIntegrationSSH(t, FakeShellMode, integrationTimeouts())
	defer listener.Close()
	defer client.Close()
	first, err := client.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	if err := first.Shell(); err != nil {
		t.Fatal(err)
	}
	second, err := client.NewSession()
	if err == nil {
		second.Close()
		t.Fatal("additional session channel was accepted")
	}
	ok, err := first.SendRequest("shell", true, nil)
	if err != nil || ok {
		t.Fatal("repeated shell request was accepted")
	}
	first.Close()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("connection handler did not terminate")
	}
}

func TestSSHIntegrationOversizedCommand(t *testing.T) {
	client, done, listener, _ := dialIntegrationSSH(t, FakeShellMode, integrationTimeouts())
	defer listener.Close()
	defer client.Close()
	session, err := client.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	stdin, err := session.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := session.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	outputs := make(chan []byte, 16)
	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		buffer := make([]byte, 1024)
		for {
			n, readErr := stdout.Read(buffer)
			if n > 0 {
				copyOfRead := append([]byte(nil), buffer[:n]...)
				outputs <- copyOfRead
			}
			if readErr != nil {
				return
			}
		}
	}()
	if err := session.Shell(); err != nil {
		t.Fatal(err)
	}
	initial := strings.Builder{}
	initialDeadline := time.NewTimer(2 * time.Second)
	for !strings.Contains(initial.String(), "# ") {
		select {
		case chunk := <-outputs:
			initial.Write(chunk)
		case <-initialDeadline.C:
			t.Fatal("shell banner and prompt were not received")
		}
	}
	initialDeadline.Stop()
	if strings.Contains(initial.String(), "kernel supla") || strings.Contains(initial.String(), "supla is an operating system") {
		t.Fatalf("legacy welcome message was displayed: %q", initial.String())
	}
	if _, err := stdin.Write([]byte(strings.Repeat("x", maxCommandBuffer+1))); err != nil {
		t.Fatal(err)
	}
	output := strings.Builder{}
	rejectionDeadline := time.NewTimer(2 * time.Second)
	found := false
	for !found {
		select {
		case chunk := <-outputs:
			output.Write(chunk)
			found = strings.Contains(output.String(), "command too long")
		case <-readDone:
			found = strings.Contains(output.String(), "command too long")
			if !found {
				t.Fatalf("oversized command response missing before EOF: %q", output.String())
			}
		case <-rejectionDeadline.C:
			t.Fatalf("oversized command response timed out: %q", output.String())
		}
	}
	rejectionDeadline.Stop()
	if !found {
		t.Fatalf("oversized input was not rejected: %q", output.String())
	}
	if err := session.Close(); err != nil {
		t.Logf("session close: %v", err)
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("oversized command connection did not terminate")
	}
	select {
	case <-readDone:
	case <-time.After(2 * time.Second):
		t.Fatal("oversized command output reader did not terminate")
	}
}

func TestSSHIntegrationSupportedModesBanBehavior(t *testing.T) {
	for _, mode := range []ServerMode{HighProtection, FakeSSH, FakeShellMode} {
		listener, done, logPath, _ := startIntegrationTrap(t, mode, integrationTimeouts())
		client, err := ssh.Dial("tcp4", listener.Addr().String(), integrationClientConfig())
		if mode == FakeShellMode {
			if err != nil {
				t.Fatalf("mode %d failed authentication: %v", mode, err)
			}
			session, sessionErr := client.NewSession()
			if sessionErr != nil {
				t.Fatal(sessionErr)
			}
			if sessionErr = session.Shell(); sessionErr != nil {
				t.Fatal(sessionErr)
			}
			session.Close()
			client.Close()
		} else if err == nil {
			client.Close()
			t.Fatalf("mode %d unexpectedly authenticated", mode)
		}
		<-done
		listener.Close()
		data, _ := os.ReadFile(logPath)
		if !strings.Contains(string(data), "[BAN_MELISIS] IP:") {
			t.Fatalf("mode %d did not record its ban event", mode)
		}
	}
}

func TestSSHIntegrationAdmissionLimitDoesNotBan(t *testing.T) {
	limiter := NewConnectionLimiter()
	limiter.maxGlobal = 1
	firstIP := "192.0.2.40"
	if _, ok := limiter.Admit(&net.TCPAddr{IP: net.ParseIP(firstIP)}); !ok {
		t.Fatal("first admission rejected")
	}
	if _, ok := limiter.Admit(&net.TCPAddr{IP: net.ParseIP("192.0.2.41")}); ok {
		t.Fatal("admission limit was not enforced")
	}
	limiter.Release(firstIP)
}

func TestSSHIntegrationAbruptDisconnectReleasesHandler(t *testing.T) {
	listener, done, _, _ := startIntegrationTrap(t, FakeSSH, integrationTimeouts())
	connection, err := net.Dial("tcp4", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	connection.Close()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("abrupt disconnect handler did not terminate")
	}
	listener.Close()
}
