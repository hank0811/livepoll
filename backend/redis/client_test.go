package redis

import (
	"strings"
	"testing"
)

// The error ends up in the server log, and a mistyped URL holds a password.
func TestNewClientKeepsPasswordOutOfErrors(t *testing.T) {
	for _, url := range []string{
		"redis://default:FAKE%PASS@h:6379", "redis://default:FAKE#PASS@h:6379", "redis://default:FAKE/PASS@h:6379",
	} {
		if _, err := NewClient(url); err == nil || strings.Contains(err.Error(), "FAKE") {
			t.Errorf("error = %v, want one without the password", err)
		}
	}
}
