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
	if mode < HighProtection || mode > FakeShellMode {
		return fmt.Errorf("invalid server mode %d: supported modes are 0, 1 and 2", mode)
	}
	return nil
}

type SystemMessages struct {
	messages map[ServerMode]string
}

func NewSystemMessages() SystemMessages {
	return SystemMessages{
		messages: map[ServerMode]string{
			HighProtection: "Started in  highprotection mode.",
			FakeSSH:        "Started in  fakessh mode.",
			FakeShellMode:  "Started in  fakeshell mode.",
		},
	}
}

func (sm SystemMessages) GetMessage(mode ServerMode) string {
	return sm.messages[mode]
}

type IPAddress struct {
	Address net.Addr
}

func (ip IPAddress) ExtractIP() net.IP {
	tcpAddress, ok := ip.Address.(*net.TCPAddr)
	if !ok {
		return nil
	}
	return tcpAddress.IP
}
