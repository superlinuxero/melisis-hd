// honeypot_logging_test.go checks escaping, bounds, rotation reopening and errors.
package main

import (
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"
)

func TestCommandLoggerWritesEscapedRecord(t *testing.T) {
	path := filepath.Join(t.TempDir(), "commands.log")
	if err := os.WriteFile(path, nil, 0660); err != nil {
		t.Fatal(err)
	}
	emulator := ShellEmulator{
		CommandLogPath: path,
		ClientIP:       IPAddress{Address: &net.TCPAddr{IP: net.ParseIP("192.0.2.7")}},
	}
	command := "écho\nforged [BAN_MELISIS] IP: 198.51.100.8\x1b[31m"
	if err := emulator.CommandLogger(command); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	record := string(data)
	if !strings.Contains(record, "\\n") || !strings.Contains(record, "\\x1b") {
		t.Fatalf("record did not escape control characters: %q", record)
	}
	if strings.ContainsAny(strings.TrimSuffix(record, "\n"), "\r\n\x1b") {
		t.Fatalf("record contains raw control characters: %q", record)
	}
	if strings.Contains(record, "\nforged") {
		t.Fatalf("record permits log injection: %q", record)
	}
	if !strings.Contains(record, "écho") {
		t.Fatalf("record lost Unicode content: %q", record)
	}
	if !regexp.MustCompile("^\\d{4}/\\d{2}/\\d{2} \\d{2}:\\d{2}:\\d{2} ").MatchString(record) {
		t.Fatalf("record has no standard log timestamp: %q", record)
	}
}

func TestCommandLoggerRejectsFIFOAndWriteFailure(t *testing.T) {
	dir := t.TempDir()
	fifo := filepath.Join(dir, "commands.pipe")
	if err := syscall.Mkfifo(fifo, 0600); err != nil {
		t.Fatal(err)
	}
	fifoEmulator := ShellEmulator{CommandLogPath: fifo}
	if err := fifoEmulator.CommandLogger("synthetic"); err == nil {
		t.Fatal("FIFO was accepted as a command log")
	}
	missing := filepath.Join(dir, "missing.log")
	missingEmulator := ShellEmulator{CommandLogPath: missing}
	if err := missingEmulator.CommandLogger("synthetic"); err == nil {
		t.Fatal("missing command log was accepted")
	}
}

func TestCommandLoggerReopensReplacementAfterRotation(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "commands.log")
	if err := os.WriteFile(path, nil, 0660); err != nil {
		t.Fatal(err)
	}
	emulator := ShellEmulator{
		CommandLogPath: path,
		ClientIP:       IPAddress{Address: &net.TCPAddr{IP: net.ParseIP("192.0.2.7")}},
	}
	if err := emulator.CommandLogger("first"); err != nil {
		t.Fatal(err)
	}
	rotated := path + ".1"
	if err := os.Rename(path, rotated); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, nil, 0660); err != nil {
		t.Fatal(err)
	}
	if err := emulator.CommandLogger("second"); err != nil {
		t.Fatal(err)
	}
	rotatedData, err := os.ReadFile(rotated)
	if err != nil {
		t.Fatal(err)
	}
	activeData, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(rotatedData), "first") ||
		strings.Contains(string(rotatedData), "second") {
		t.Fatalf("rotated command log changed unexpectedly: %q", rotatedData)
	}
	if !strings.Contains(string(activeData), "second") {
		t.Fatalf("replacement command log did not receive the new record: %q", activeData)
	}
}
