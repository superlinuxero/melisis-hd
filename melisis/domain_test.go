// domain_test.go verifies supported operating modes and rejects retired values.
package main

import "testing"

func TestValidateServerMode(t *testing.T) {
	for _, mode := range []ServerMode{HighProtection, FakeSSH, FakeShellMode} {
		if err := validateServerMode(mode); err != nil {
			t.Errorf("mode %d should be valid: %v", mode, err)
		}
	}
	for _, mode := range []ServerMode{-1, 3, 4, 99} {
		if err := validateServerMode(mode); err == nil {
			t.Errorf("mode %d should be rejected", mode)
		}
	}
}
