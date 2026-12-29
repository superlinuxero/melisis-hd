package main

import (
	"fmt"
	"net"
	"os"
	"sync"
)

type BanLogger struct {
	FilePath string
}

var banLogMu sync.Mutex

func (logger BanLogger) RegisterBan(ip net.IP) error {
	if ip == nil || net.ParseIP(ip.String()) == nil {
		return fmt.Errorf("refusing ban event for invalid IP address")
	}

	banLogMu.Lock()
	defer banLogMu.Unlock()

	file, err := logger.openLogFile()
	if err != nil {
		return err
	}
	defer file.Close()

	return logger.writeRecord(file, ip)
}

func (logger BanLogger) openLogFile() (*os.File, error) {
	file, err := openExistingRegularFile(logger.FilePath, os.O_APPEND|os.O_WRONLY)
	if err != nil {
		return nil, fmt.Errorf("cannot open lockout log: %w", err)
	}
	return file, nil
}

func (logger BanLogger) writeRecord(file *os.File, ip net.IP) error {
	record := fmt.Sprintf("[BAN_MELISIS] IP: %s\n", ip)
	if _, err := file.WriteString(record); err != nil {
		return fmt.Errorf("cannot write ban event: %w", err)
	}
	return nil
}
