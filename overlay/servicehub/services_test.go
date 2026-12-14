package servicehub

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestValidateTCPTarget(t *testing.T) {
	ok := []string{"127.0.0.1:27017", "localhost:6379", "[::1]:5432"}
	bad := []string{":80", "host:", "host:99999", "a b:1", "host", "host:0", "host:-1", "host:abc"}
	for _, s := range ok {
		if err := validateTCPTarget(s); err != nil {
			t.Errorf("validateTCPTarget(%q) = %v, want nil", s, err)
		}
	}
	for _, s := range bad {
		if err := validateTCPTarget(s); err == nil {
			t.Errorf("validateTCPTarget(%q) accepted", s)
		}
	}
}

func TestValidateHTTPTarget(t *testing.T) {
	if err := validateHTTPTarget("http://127.0.0.1:8080"); err != nil {
		t.Errorf("http target rejected: %v", err)
	}
	if err := validateHTTPTarget("https://127.0.0.1:8443"); err != nil {
		t.Errorf("https target rejected: %v", err)
	}
	for _, s := range []string{"ftp://x", "127.0.0.1:80", "", "http://"} {
		if err := validateHTTPTarget(s); err == nil {
			t.Errorf("validateHTTPTarget(%q) accepted", s)
		}
	}
}

func TestAddTCPIssuesUniqueTokensAndList(t *testing.T) {
	h, _ := newTestHub(t)
	svc1, tok1, err := h.AddTCP("mongo", "127.0.0.1:27017")
	if err != nil {
		t.Fatalf("AddTCP: %v", err)
	}
	svc2, tok2, err := h.AddTCP("redis", "127.0.0.1:6379")
	if err != nil {
		t.Fatalf("AddTCP: %v", err)
	}
	if svc1.ID == svc2.ID {
		t.Error("duplicate service IDs")
	}
	if tok1 == tok2 || len(tok1) < 32 {
		t.Errorf("tokens not unique/strong: %q %q", tok1, tok2)
	}
	if svc1.Name != "mongo" || svc1.Target != "127.0.0.1:27017" {
		t.Errorf("svc1 = %+v", svc1)
	}
	list := h.ListServices()
	if len(list) != 2 {
		t.Fatalf("ListServices len = %d, want 2", len(list))
	}
	// JSON-safe entries must not leak the token.
	for _, e := range list {
		m, ok := e.(map[string]any)
		if !ok {
			t.Fatalf("entry type %T", e)
		}
		if _, has := m["token"]; has {
			t.Error("ListServices leaked token")
		}
	}
}

func TestAddHTTPAndRemove(t *testing.T) {
	h, _ := newTestHub(t)
	svc, _, err := h.AddHTTP("web", "http://127.0.0.1:9000")
	if err != nil {
		t.Fatalf("AddHTTP: %v", err)
	}
	if err := validateHTTPTarget("ftp://x"); err == nil {
		t.Error("sanity")
	}
	if len(h.ListServices()) != 1 {
		t.Fatal("expected 1 service")
	}
	h.RemoveService(svc.ID)
	if len(h.ListServices()) != 0 {
		t.Error("service not removed")
	}
}

// Names are pasted into the client shell command the panel generates, so only
// characters that need no quoting are allowed.
func TestValidateName(t *testing.T) {
	for _, ok := range []string{"mongo", "db-2_primary.local", "A1"} {
		if err := validateName(ok); err != nil {
			t.Errorf("validateName(%q) = %v, want nil", ok, err)
		}
	}
	bad := []string{"", "a b", "a/b", "$(id)", "x;y", "a`b`", strings.Repeat("a", 65)}
	for _, name := range bad {
		if err := validateName(name); err == nil {
			t.Errorf("validateName(%q) accepted", name)
		}
	}
}

// The panel's "Client link" button rotates before showing the command, so a
// rotated service must hand out a working token and retire the old one.
func TestServiceRotateReplacesToken(t *testing.T) {
	h, srv := newTestHub(t)
	api := adminSession(t, h, srv)
	target, stop := echoServer(t)
	defer stop()
	svc, oldToken, err := h.AddTCP("echo", target)
	if err != nil {
		t.Fatal(err)
	}

	resp := api("POST", "/admin/api/service.rotate", map[string]any{"id": svc.ID})
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("rotate status %d: %s", resp.StatusCode, readAll(t, resp))
	}
	var rr struct {
		Token string `json:"token"`
	}
	body := readAll(t, resp)
	if err := json.Unmarshal([]byte(body), &rr); err != nil {
		t.Fatal(err)
	}
	if rr.Token == "" || rr.Token == oldToken {
		t.Fatalf("rotated token = %q, want a fresh one", rr.Token)
	}

	conn, resp2, err := dialBridge(t, srv, h.cfg.BasePath, svc.Name, oldToken)
	if err == nil {
		conn.Close()
		t.Fatal("old token still opens the bridge")
	}
	resp2.Body.Close()
	if resp2.StatusCode != 401 {
		t.Errorf("old token status = %d, want 401", resp2.StatusCode)
	}
	conn, _, err = dialBridge(t, srv, h.cfg.BasePath, svc.Name, rr.Token)
	if err != nil {
		t.Fatalf("rotated token rejected: %v", err)
	}
	conn.Close()
}
