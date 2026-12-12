//go:build !linux

// Package proc hides the agent on the host. Non-linux builds are no-ops.
package proc

import (
	"os"
	"strings"
)

// IsMemfd reports whether this process was exec'd from a memfd.
func IsMemfd() bool { return false }

// IsChild reports whether this process is the detached memfd child.
func IsChild() bool { return false }

// LaunchFromMemfd is a no-op off linux.
func LaunchFromMemfd() error { return nil }

// SelfDelete is a no-op off linux.
func SelfDelete() error { return nil }

// SilenceOutput is a no-op off linux.
func SilenceOutput() error { return nil }

// PickPname returns a placeholder off linux.
func PickPname() string { return "atd" }

// Apply is a no-op off linux.
func Apply(pname string, argvTail []string) error { return nil }

// LeftBehind reports an on-disk copy that could not be removed; off linux
// there is no memfd dance, so nothing to report.
func LeftBehind() string { return "" }

// Harden is a no-op off linux.
func Harden() error { return nil }

// WriteStatusFile persists the deploy info at path with 0600.
func WriteStatusFile(path, value string) error {
	if !strings.HasSuffix(value, "\n") {
		value += "\n"
	}
	_ = os.Remove(path)
	return os.WriteFile(path, []byte(value), 0o600)
}

// WriteURL persists value at path with 0600.
func WriteURL(path, value string) error {
	if len(value) == 0 || value[len(value)-1] != '\n' {
		value += "\n"
	}
	return os.WriteFile(path, []byte(value), 0o600)
}
