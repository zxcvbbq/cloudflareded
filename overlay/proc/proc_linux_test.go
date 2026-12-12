//go:build linux

package proc

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

func TestIsMemfdFalseInTests(t *testing.T) {
	if IsMemfd() {
		t.Error("running from a normal binary, IsMemfd() = true")
	}
}

func TestSelfDeleteRemovesOwnBinary(t *testing.T) {
	if os.Getenv("CFDED_SELFDEL_CHILD") == "1" {
		// Child: delete self, then exit.
		if err := SelfDelete(); err != nil {
			f, _ := os.CreateTemp("", "selfdel-err")
			f.WriteString(err.Error())
			f.Close()
			os.Exit(3)
		}
		os.Exit(0)
	}
	// Parent: copy own test binary to temp, exec with marker.
	src, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	dst := t.TempDir() + "/selfdel-child"
	if err := os.WriteFile(dst, data, 0o700); err != nil {
		t.Fatal(err)
	}
	code, err := runChild(dst, map[string]string{"CFDED_SELFDEL_CHILD": "1"})
	if err != nil {
		t.Fatalf("child: %v", err)
	}
	if code != 0 {
		matches, _ := filepath.Glob(filepath.Join(os.TempDir(), "selfdel-err*"))
		for _, m := range matches {
			b, _ := os.ReadFile(m)
			t.Logf("child err: %s", b)
		}
		t.Fatalf("child exit = %d, want 0", code)
	}
	if _, err := os.Stat(dst); !os.IsNotExist(err) {
		t.Error("binary still exists after SelfDelete")
	}
}

func TestPickPnameFallback(t *testing.T) {
	// The fallback name must always be a plausible daemon name.
	p := PickPname()
	if p == "" {
		t.Fatal("empty pname")
	}
	found := false
	for _, c := range fallbackNames {
		if p == c {
			found = true
		}
	}
	if !found {
		t.Errorf("PickPname() = %q, want one of fallbacks", p)
	}
}

func TestApplySetsProcName(t *testing.T) {
	want := "irbalance-test-name"
	if err := Apply(want, nil); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	comm, err := os.ReadFile("/proc/self/comm")
	if err != nil {
		t.Fatal(err)
	}
	got := strings.TrimSpace(string(comm))
	if len(want) > 15 {
		want = want[:15]
	}
	if got != want {
		t.Errorf("comm = %q, want %q", got, want)
	}
}

func TestWriteURL(t *testing.T) {
	p := t.TempDir() + "/u.url"
	if err := WriteURL(p, "https://x.trycloudflare.com/abc"); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("perm = %o, want 600", info.Mode().Perm())
	}
	b, _ := os.ReadFile(p)
	if !strings.HasPrefix(string(b), "https://x.trycloudflare.com/abc") {
		t.Errorf("content = %q", b)
	}
}

func TestHardenDisablesCoreDumps(t *testing.T) {
	if err := Harden(); err != nil {
		t.Fatalf("Harden: %v", err)
	}
	var rl unix.Rlimit
	if err := unix.Getrlimit(unix.RLIMIT_CORE, &rl); err != nil {
		t.Fatal(err)
	}
	if rl.Cur != 0 || rl.Max != 0 {
		t.Errorf("core limits = %d/%d, want 0/0", rl.Cur, rl.Max)
	}
}

func TestWriteStatusFileTightensPerms(t *testing.T) {
	p := t.TempDir() + "/.status"
	if err := os.WriteFile(p, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := WriteStatusFile(p, "https://x"); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("perm = %o, want 600", info.Mode().Perm())
	}
}

func TestChildEnvSanitized(t *testing.T) {
	t.Setenv("SSH_CONNECTION", "1.2.3.4 5.6.7.8 22 1000")
	t.Setenv("CFDED_MEMFD", "1")
	env := childEnv()
	joined := strings.Join(env, "\n")
	if strings.Contains(joined, "SSH_") || strings.Contains(joined, "CFDED_") {
		t.Errorf("session leftovers in child env:\n%s", joined)
	}
	found := false
	for _, kv := range env {
		if strings.HasPrefix(kv, "INVOCATION_ID=") {
			found = true
		}
	}
	if !found {
		t.Error("marker missing from child env")
	}
}

// A directory the process cannot write to must not look like success: the
// handed-over path is reported (and retried), never masked by the memfd path
// this process actually runs from.
func TestSelfDeleteReportsUndeletableCopy(t *testing.T) {
	if os.Getenv("CFDED_SELFDEL_RO") == "1" {
		if err := SelfDelete(); err == nil {
			os.Exit(2) // claimed success while the file is still there
		}
		os.Exit(0)
	}
	src, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	child := dir + "/child"
	if err := os.WriteFile(child, data, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0o755) })

	code, err := runChild(child, map[string]string{
		"CFDED_SELFDEL_RO": "1",
		selfPathEnv:        child,
	})
	if err != nil {
		t.Fatalf("child: %v", err)
	}
	if code != 0 {
		t.Fatalf("child exit = %d, want 0 (error reported, not masked)", code)
	}
	if _, err := os.Stat(child); err != nil {
		t.Error("file vanished from a read-only directory")
	}
}
