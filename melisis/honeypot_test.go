// honeypot_test.go exercises fake-shell input handling with synthetic data.
package main

import (
	"bytes"
	"log"
	"net"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

func TestVerifyPasswordDoesNotRecordPassword(t *testing.T) {
	originalWriter := log.Writer()
	defer log.SetOutput(originalWriter)
	var output bytes.Buffer
	log.SetOutput(&output)
	trap := Trap{Mode: FakeSSH}
	_, _ = trap.verifyPassword(testConnMetadata{user: "synthetic-user"}, []byte("synthetic-password"))
	if strings.Contains(output.String(), "synthetic-password") {
		t.Fatal("authentication log contains the synthetic password")
	}
	if !strings.Contains(output.String(), "synthetic-user") {
		t.Fatal("authentication log does not contain the synthetic user")
	}
}

type testConnMetadata struct{ user string }

func (m testConnMetadata) User() string          { return m.user }
func (m testConnMetadata) SessionID() []byte     { return nil }
func (m testConnMetadata) ClientVersion() []byte { return nil }
func (m testConnMetadata) ServerVersion() []byte { return nil }
func (m testConnMetadata) RemoteAddr() net.Addr  { return &net.TCPAddr{} }
func (m testConnMetadata) LocalAddr() net.Addr   { return &net.TCPAddr{} }

var _ ssh.ConnMetadata = testConnMetadata{}
