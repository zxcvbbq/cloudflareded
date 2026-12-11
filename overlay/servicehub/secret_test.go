package servicehub

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadOrCreateSecretCreatesAndVerifies(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "secret.bin")

	sec, err := LoadOrCreateSecret(path, "hunter2", "abc123def456")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if sec.BasePath != "abc123def456" {
		t.Errorf("BasePath = %q, want abc123def456", sec.BasePath)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if runtime := info.Mode().Perm(); runtime != 0o600 {
		t.Errorf("perm = %o, want 600", runtime)
	}

	// Reload with correct password verifies.
	sec2, err := LoadOrCreateSecret(path, "hunter2", "")
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if string(sec2.Verifier) != string(sec.Verifier) {
		t.Error("verifier mismatch after reload")
	}
	if sec2.BasePath != sec.BasePath {
		t.Errorf("BasePath changed on reload: %q != %q", sec2.BasePath, sec.BasePath)
	}

	// Wrong password must not overwrite and must error.
	if _, err := LoadOrCreateSecret(path, "wrong", ""); err == nil {
		t.Error("wrong password accepted")
	}
	data, _ := os.ReadFile(path)
	if len(data) == 0 {
		t.Error("secret file was clobbered by failed attempt")
	}
}

func TestRandomBasePathGeneration(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 20; i++ {
		dir := t.TempDir()
		sec, err := LoadOrCreateSecret(filepath.Join(dir, "s"), "pw", "")
		if err != nil {
			t.Fatalf("create: %v", err)
		}
		if len(sec.BasePath) != 12 {
			t.Fatalf("BasePath len = %d, want 12", len(sec.BasePath))
		}
		for _, r := range sec.BasePath {
			if !('a' <= r && r <= 'z' || '0' <= r && r <= '9') {
				t.Fatalf("BasePath %q has non [a-z0-9] char", sec.BasePath)
			}
		}
		if seen[sec.BasePath] {
			t.Fatalf("duplicate BasePath %q", sec.BasePath)
		}
		seen[sec.BasePath] = true
	}
}

func TestVerifyPasswordConstantTimeFallback(t *testing.T) {
	sec := &Secret{Salt: make([]byte, 16)}
	// Verifier for a secret never created must not panic and must reject.
	if sec.verify("anything") {
		t.Error("empty verifier accepted a password")
	}
	if strings.Contains("", "x") {
		t.Error("sanity")
	}
}
