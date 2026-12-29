package main

import (
	"os"
	"path/filepath"
	"strings"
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
			app := appForConfigTest(t, "[conf]\nip = 127.0.0.1\n"+test.body+"\n")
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

func appForConfigTest(t *testing.T, contents string) ServerApp {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "melisis.conf")
	if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
		t.Fatalf("write temporary configuration: %v", err)
	}
	return ServerApp{Config: Configuration{Path: dir, Filename: "melisis.conf"}}
}
