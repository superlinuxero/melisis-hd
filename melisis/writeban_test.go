package main

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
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
