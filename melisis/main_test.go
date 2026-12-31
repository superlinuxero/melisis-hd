// main_test.go verifies identity rejection and strict configuration validation.
package main

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestLoadConfigReadsValidModeFromFile(t *testing.T) {
	app := appForConfigTest(t, "[conf]\nip = 127.0.0.1\nport = 2222\nmode = 2\n")

	if err := app.loadConfig(); err != nil {
		t.Fatalf("loadConfig returned an error for a valid mode: %v", err)
	}
	if app.Config.BindIP != "127.0.0.1" || app.Config.Port != 2222 || app.Config.RunningMode != FakeShellMode {
		t.Fatalf("loadConfig did not preserve configuration values: %+v", app.Config)
	}
}

func TestLoadConfigRejectsInvalidModeValues(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{name: "non-numeric", body: "mode = nope", want: "not an integer"},
		{name: "negative", body: "mode = -1", want: "supported modes"},
		{name: "out of range", body: "mode = 3", want: "supported modes"},
		{name: "empty", body: "mode =", want: "is empty"},
		{name: "missing", body: "port = 2222", want: "missing conf.mode"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			app := appForConfigTest(t, "[conf]\nip = 127.0.0.1\nport = 22\n"+test.body+"\n")
			err := app.loadConfig()
			if err == nil {
				t.Fatal("loadConfig accepted an invalid mode")
			}
			if !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error %q does not contain %q", err, test.want)
			}
		})
	}
}

func TestLoadConfigRejectsInvalidIPAndPort(t *testing.T) {
	tests := []struct {
		name string
		ip   string
		port string
	}{
		{name: "missing IP", port: "22"},
		{name: "empty IP", ip: "", port: "22"},
		{name: "invalid IP", ip: "not-an-ip", port: "22"},
		{name: "missing port", ip: "127.0.0.1"},
		{name: "empty port", ip: "127.0.0.1", port: ""},
		{name: "non-numeric port", ip: "127.0.0.1", port: "ssh"},
		{name: "zero port", ip: "127.0.0.1", port: "0"},
		{name: "port too high", ip: "127.0.0.1", port: "65536"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			body := "[conf]\n"
			if test.name != "missing IP" {
				body += "ip = " + test.ip + "\n"
			}
			if test.name != "missing port" {
				body += "port = " + test.port + "\n"
			}
			body += "mode = 0\n"
			app := appForConfigTest(t, body)
			if err := app.loadConfig(); err == nil {
				t.Fatal("loadConfig accepted invalid IP or port")
			}
		})
	}
}

func TestLoadConfigMissingFileDoesNotCreateConfiguration(t *testing.T) {
	dir := t.TempDir()
	app := ServerApp{Config: Configuration{Path: dir, Filename: "missing.conf"}}

	if err := app.loadConfig(); err == nil {
		t.Fatal("loadConfig accepted a missing configuration")
	}
	if _, err := os.Stat(filepath.Join(dir, "missing.conf")); !os.IsNotExist(err) {
		t.Fatal("loadConfig created a missing configuration file")
	}
}

func TestLoadConfigRejectsSymlinkAndNonRegularFile(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target.conf")
	if err := os.WriteFile(target, []byte("[conf]\nip = 127.0.0.1\nport = 22\nmode = 0\n"), 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link.conf")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	linkApp := ServerApp{Config: Configuration{Path: dir, Filename: "link.conf"}}
	if err := linkApp.loadConfig(); err == nil {
		t.Fatal("loadConfig accepted a symbolic link")
	}
	directoryApp := ServerApp{Config: Configuration{Path: dir, Filename: "."}}
	if err := directoryApp.loadConfig(); err == nil {
		t.Fatal("loadConfig accepted a directory")
	}
	fifo := filepath.Join(dir, "config.pipe")
	if err := syscall.Mkfifo(fifo, 0600); err != nil {
		t.Fatal(err)
	}
	fifoApp := ServerApp{Config: Configuration{Path: dir, Filename: "config.pipe"}}
	if err := fifoApp.loadConfig(); err == nil {
		t.Fatal("loadConfig accepted a FIFO")
	}
}

func TestValidateIdentityRejectsRoot(t *testing.T) {
	tests := []struct {
		name string
		uid  int
		euid int
	}{
		{name: "real root", uid: 0, euid: 1000},
		{name: "effective root", uid: 1000, euid: 0},
		{name: "both root", uid: 0, euid: 0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := validateIdentity(test.uid, test.euid); err == nil {
				t.Fatal("root identity was accepted")
			}
		})
	}
}

func appForConfigTest(t *testing.T, contents string) ServerApp {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "melisis.conf")
	if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
		t.Fatalf("write temporary configuration: %v", err)
	}
	return ServerApp{Config: Configuration{Path: dir, Filename: "melisis.conf"}}
}
