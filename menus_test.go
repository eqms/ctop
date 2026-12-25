package main

import (
	"slices"
	"testing"
)

func TestShellCommand(t *testing.T) {
	for _, shell := range []string{"/bin/ash", "bash -c id", "/bin/../tmp/sh", "/tmp/bash"} {
		if cmd, err := shellCommand(shell); err == nil {
			t.Errorf("shellCommand(%q) = %q, want an error", shell, cmd)
		}
	}
	if cmd, err := shellCommand("/bin/bash"); err != nil || !slices.Equal(cmd, []string{"/bin/bash", "-l"}) {
		t.Errorf("shellCommand(/bin/bash) = %q, %v", cmd, err)
	}
	for _, shell := range []string{"", "sh", "/bin/sh"} {
		if cmd, err := shellCommand(shell); err != nil || cmd[0] != "sh" {
			t.Errorf("shellCommand(%q) = %q, %v, want auto-detection via sh", shell, cmd, err)
		}
	}
}
