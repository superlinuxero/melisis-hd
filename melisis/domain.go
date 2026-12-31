// domain.go defines operating modes and user-visible system messages.
package main

import (
	"fmt"
	"net"
)

type ServerMode int

const (
	HighProtection ServerMode = iota
	FakeSSH
	FakeShellMode
)

func validateServerMode(mode ServerMode) error {
	// Fail closed so retired or unsupported modes cannot silently change behavior.
	if mode < HighProtection || mode > FakeShellMode {
		return fmt.Errorf("invalid server mode %d: supported modes are 0, 1 and 2", mode)
	}
	return nil
}

type SystemMessages struct {
	messages map[ServerMode]string
}

func NewSystemMessages() SystemMessages {
	// Build messages only for the three supported defensive modes.
	return SystemMessages{
		messages: map[ServerMode]string{
			HighProtection: "Started in  highprotection mode.",
			FakeSSH:        "Started in  fakessh mode.",
			FakeShellMode:  "Started in  fakeshell mode.",
		},
	}
}

func (sm SystemMessages) GetMessage(mode ServerMode) string {
	// Return the startup message selected after configuration validation.
	return sm.messages[mode]
}

type IPAddress struct {
	Address net.Addr
}

func (ip IPAddress) ExtractIP() net.IP {
	// Extract only TCP peer addresses; malformed address types yield nil.
	tcpAddress, ok := ip.Address.(*net.TCPAddr)
	if !ok {
		return nil
	}
	return tcpAddress.IP
}
