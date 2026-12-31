// writeban_test.go verifies safe synthetic ban records and file error handling.
package main

import (
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

func TestRegisterBanRejectsInvalidIP(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ban.log")
	if err := os.WriteFile(path, nil, 0660); err != nil {
		t.Fatal(err)
	}
	if err := (BanLogger{FilePath: path}).RegisterBan(nil); err == nil {
		t.Fatal("invalid IP was accepted")
	}
}

func TestRegisterBanRejectsMissingSymlinkAndNonRegularFiles(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target.log")
	if err := os.WriteFile(target, nil, 0660); err != nil {
		t.Fatal(err)
	}

	symlink := filepath.Join(dir, "link.log")
	if err := os.Symlink(target, symlink); err != nil {
		t.Fatal(err)
	}
	if err := (BanLogger{FilePath: symlink}).RegisterBan(testIP()); err == nil {
		t.Fatal("symbolic link was accepted")
	}
	if err := (BanLogger{FilePath: filepath.Join(dir, "missing.log")}).RegisterBan(testIP()); err == nil {
		t.Fatal("missing log file was accepted")
	}
	if err := (BanLogger{FilePath: dir}).RegisterBan(testIP()); err == nil {
		t.Fatal("directory was accepted as a log file")
	}
	fifo := filepath.Join(dir, "events.pipe")
	if err := syscall.Mkfifo(fifo, 0600); err != nil {
		t.Fatal(err)
	}
	if err := (BanLogger{FilePath: fifo}).RegisterBan(testIP()); err == nil {
		t.Fatal("FIFO was accepted as a write log")
	}
}

func TestRegisterBanReopensReplacementAfterRotation(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "ban.log")
	if err := os.WriteFile(path, nil, 0660); err != nil {
		t.Fatal(err)
	}
	logger := BanLogger{FilePath: path}
	if err := logger.RegisterBan(testIP()); err != nil {
		t.Fatal(err)
	}
	rotated := path + ".1"
	if err := os.Rename(path, rotated); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, nil, 0660); err != nil {
		t.Fatal(err)
	}
	if err := logger.RegisterBan(net.ParseIP("192.0.2.2")); err != nil {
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
	if strings.Count(string(rotatedData), "[BAN_MELISIS]") != 1 {
		t.Fatalf("rotated log changed after replacement: %q", rotatedData)
	}
	if !strings.Contains(string(activeData), "192.0.2.2") {
		t.Fatalf("replacement log did not receive the new record: %q", activeData)
	}
}

func TestRegisterBanConcurrentWritesRemainComplete(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ban.log")
	if err := os.WriteFile(path, nil, 0660); err != nil {
		t.Fatal(err)
	}
	const writers = 32
	var group sync.WaitGroup
	for i := 0; i < writers; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			if err := (BanLogger{FilePath: path}).RegisterBan(testIP()); err != nil {
				t.Errorf("RegisterBan failed: %v", err)
			}
		}()
	}
	group.Wait()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if count := strings.Count(string(data), "[BAN_MELISIS] IP: 192.0.2.1\n"); count != writers {
		t.Fatalf("got %d complete ban records, want %d", count, writers)
	}
}

func TestRegisterBanTimestampAndIPv6(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ban.log")
	if err := os.WriteFile(path, nil, 0660); err != nil {
		t.Fatal(err)
	}
	if err := (BanLogger{FilePath: path}).RegisterBan(net.ParseIP("2001:db8::1")); err != nil {
		t.Fatal(err)
	}
	line, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.SplitN(strings.TrimSpace(string(line)), " ", 2)
	if len(parts) != 2 {
		t.Fatalf("invalid record structure: %q", line)
	}
	if _, err := time.Parse(time.RFC3339, parts[0]); err != nil {
		t.Fatalf("invalid RFC3339 timestamp: %v", err)
	}
	if parts[1] != "[BAN_MELISIS] IP: 2001:db8::1" {
		t.Fatalf("unexpected IPv6 record: %q", parts[1])
	}
}

func TestBanRecordTimestampOrderingAndShape(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ban.log")
	if err := os.WriteFile(path, nil, 0660); err != nil {
		t.Fatal(err)
	}
	logger := BanLogger{FilePath: path}
	if err := logger.RegisterBan(net.ParseIP("192.0.2.1")); err != nil {
		t.Fatal(err)
	}
	firstTime := time.Now().UTC()
	if err := logger.RegisterBan(net.ParseIP("192.0.2.2")); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 2 {
		t.Fatalf("got %d records, want 2", len(lines))
	}
	recordPattern := regexp.MustCompile("^\\d{4}-\\d{2}-\\d{2}T[^ ]+Z \\[BAN_MELISIS\\] IP: (?:\\d{1,3}\\.){3}\\d{1,3}$")
	var previous time.Time
	for _, line := range lines {
		if !recordPattern.MatchString(line) {
			t.Fatalf("malformed ban record: %q", line)
		}
		timestamp, parseErr := time.Parse(time.RFC3339, strings.SplitN(line, " ", 2)[0])
		if parseErr != nil {
			t.Fatal(parseErr)
		}
		if !previous.IsZero() && timestamp.Before(previous) {
			t.Fatalf("timestamps are out of order")
		}
		previous = timestamp
	}
	if previous.Before(firstTime.Add(-time.Second)) {
		t.Fatalf("record timestamp predates registration")
	}
	if recordPattern.MatchString("2026-12-30T06:15:32Z [BAN_MELISIS] IP: forged") {
		t.Fatal("forged record matched")
	}
}

func TestSanitizeLogFieldEscapesInjectionAndLimitsLength(t *testing.T) {
	value := "user\nforged [BAN_MELISIS] IP: 198.51.100.1\x1b[31m"
	sanitized := sanitizeLogField(value, 16)
	if strings.ContainsAny(sanitized, "\r\n\x1b") {
		t.Fatalf("sanitized value contains raw control characters: %q", sanitized)
	}
	if len(sanitized) > 16 {
		t.Fatalf("sanitized value is not bounded: %d", len(sanitized))
	}
}

func testIP() net.IP {
	return net.ParseIP("192.0.2.1")
}
