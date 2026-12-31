// writeban.go records validated UTC ban events for external Fail2Ban processing.
package main

import (
	"fmt"
	"net"
	"os"
	"sync"
	"time"
)

type BanLogger struct {
	FilePath string
}

var banLogMu sync.Mutex

func (logger BanLogger) RegisterBan(ip net.IP) error {
	// Serialize append operations so each UTC Fail2Ban record remains complete.
	canonicalIP := canonicalIP(ip)
	if canonicalIP == "" {
		return fmt.Errorf("refusing ban event for invalid IP address")
	}

	banLogMu.Lock()
	defer banLogMu.Unlock()

	file, err := logger.openLogFile()
	if err != nil {
		return err
	}
	defer file.Close()

	return logger.writeRecord(file, canonicalIP)
}

func canonicalIP(ip net.IP) string {
	// Return canonical IPv4/IPv6 text and reject nil or unparsable input.
	if ip == nil {
		return ""
	}
	parsed := net.ParseIP(ip.String())
	if parsed == nil {
		return ""
	}
	if ipv4 := parsed.To4(); ipv4 != nil {
		return ipv4.String()
	}
	if ipv6 := parsed.To16(); ipv6 != nil {
		return ipv6.String()
	}
	return ""
}

func (logger BanLogger) openLogFile() (*os.File, error) {
	// Reopen the validated regular file on every event so external rotation works.
	file, err := openExistingRegularFile(logger.FilePath, os.O_APPEND|os.O_WRONLY)
	if err != nil {
		return nil, fmt.Errorf("cannot open lockout log: %w", err)
	}
	return file, nil
}

func (logger BanLogger) writeRecord(file *os.File, ip string) error {
	// UTC RFC3339 timestamps make events portable across host time zones.
	record := fmt.Sprintf("%s [BAN_MELISIS] IP: %s\n",
		time.Now().UTC().Format(time.RFC3339), ip)
	if _, err := file.WriteString(record); err != nil {
		return fmt.Errorf("cannot write ban event: %w", err)
	}
	return nil
}
