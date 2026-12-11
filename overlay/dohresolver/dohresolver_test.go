package dohresolver

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLookupViaDoH(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("name") != "api.example.test" {
			t.Errorf("unexpected name %q", r.URL.Query().Get("name"))
		}
		json.NewEncoder(w).Encode(map[string]any{
			"Status": 0,
			"Answer": []map[string]any{{"type": 1, "data": "203.0.113.7"}},
		})
	}))
	defer srv.Close()
	old := Endpoints
	Endpoints = []string{srv.URL}
	defer func() { Endpoints = old }()

	r := New()
	addrs, err := r.LookupHost(context.Background(), "api.example.test")
	if err != nil {
		t.Fatal(err)
	}
	if len(addrs) != 1 || addrs[0] != "203.0.113.7" {
		t.Errorf("addrs = %v", addrs)
	}
	// Second lookup served from cache.
	srv.Close()
	if _, err := r.LookupHost(context.Background(), "api.example.test"); err != nil {
		t.Errorf("cache miss: %v", err)
	}
}

func TestIPLiteralBypassesDoH(t *testing.T) {
	old := Endpoints
	Endpoints = []string{"https://127.0.0.1:1/dns-query"}
	defer func() { Endpoints = old }()
	r := New()
	conn, err := r.DialContext(context.Background(), "tcp", "127.0.0.1:1")
	if err == nil {
		conn.Close()
		t.Skip("port 1 unexpectedly open")
	}
	// The failure must be a dial error, not a DNS error.
	if strings.Contains(err.Error(), "doh") {
		t.Errorf("IP literal went through DoH: %v", err)
	}
}

func TestDialFallsBackToSystemResolver(t *testing.T) {
	old := Endpoints
	Endpoints = []string{"https://127.0.0.1:1/dns-query"}
	defer func() { Endpoints = old }()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
	r := New()
	_, err = r.DialContext(context.Background(), "tcp", "localhost:"+portOf(t, ln))
	if err != nil {
		t.Fatalf("fallback dial failed: %v", err)
	}
}

func portOf(t *testing.T, ln net.Listener) string {
	t.Helper()
	_, p, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	return p
}
