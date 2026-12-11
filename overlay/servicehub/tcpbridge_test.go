package servicehub

import (
	"strconv"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// echoServer echoes raw TCP bytes back.
func echoServer(t *testing.T) (addr string, close func()) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				buf := make([]byte, 4096)
				for {
					n, err := c.Read(buf)
					if n > 0 {
						if _, werr := c.Write(buf[:n]); werr != nil {
							return
						}
					}
					if err != nil {
						return
					}
				}
			}(c)
		}
	}()
	return ln.Addr().String(), func() { ln.Close() }
}

func dialBridge(t *testing.T, srv *httptest.Server, basePath, svcID, token string) (*websocket.Conn, *http.Response, error) {
	t.Helper()
	u := "ws" + strings.TrimPrefix(srv.URL, "http") + "/" + basePath + "/tcp/" + svcID
	hdr := http.Header{}
	if token != "" {
		hdr.Set("X-Session-Id", token)
	}
	d := websocket.Dialer{HandshakeTimeout: 5 * time.Second}
	return d.Dial(u, hdr)
}

func TestServeTCPBridgeEcho(t *testing.T) {
	h, srv := newTestHub(t)
	target, stop := echoServer(t)
	defer stop()
	svc, token, err := h.AddTCP("echo", target)
	if err != nil {
		t.Fatal(err)
	}

	// Without token: rejected before upgrade.
	conn, resp, err := dialBridge(t, srv, h.cfg.BasePath, svc.ID, "")
	if err == nil {
		conn.Close()
		t.Fatal("dial without token succeeded")
	}
	if resp == nil || resp.StatusCode != 401 {
		t.Fatalf("status without token = %v, want 401", resp)
	}

	// With token: bridge echoes.
	conn, _, err = dialBridge(t, srv, h.cfg.BasePath, svc.ID, token)
	if err != nil {
		t.Fatalf("dial with token: %v", err)
	}
	defer conn.Close()
	payload := []byte("hello bridge")
	if err := conn.WriteMessage(websocket.BinaryMessage, payload); err != nil {
		t.Fatal(err)
	}
	conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	_, got, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(got) != string(payload) {
		t.Errorf("echo got %q, want %q", got, payload)
	}
}

func TestRevokeToken(t *testing.T) {
	h, srv := newTestHub(t)
	target, stop := echoServer(t)
	defer stop()
	svc, token, err := h.AddTCP("echo", target)
	if err != nil {
		t.Fatal(err)
	}
	h.RevokeToken(svc.ID)
	_, resp, err := dialBridge(t, srv, h.cfg.BasePath, svc.ID, token)
	if err == nil {
		t.Fatal("revoked token accepted")
	}
	if resp == nil || resp.StatusCode != 401 {
		t.Fatalf("status after revoke = %v, want 401", resp)
	}
}

func TestServeTCPForbidsHubPort(t *testing.T) {
	h, srv := newTestHub(t)
	h.setForbiddenPort(srvPort(srv))
	svc, token, err := h.AddTCP("self", "127.0.0.1:"+strconv.Itoa(srvPort(srv)))
	if err != nil {
		t.Fatal(err)
	}
	_, resp, err := dialBridge(t, srv, h.cfg.BasePath, svc.ID, token)
	if err == nil {
		t.Fatal("dial to hub port accepted")
	}
	if resp == nil || resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status for forbidden dial = %v, want 400", resp)
	}
}

func srvPort(srv *httptest.Server) int {
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))
	n, _ := strconv.Atoi(port)
	return n
}

// bridge never blocks the test goroutine on a stuck reader
var _ sync.WaitGroup // keep sync import when adjusting

func TestServeTCPBridgeByName(t *testing.T) {
	h, srv := newTestHub(t)
	target, stop := echoServer(t)
	defer stop()
	svc, token, err := h.AddTCP("mongo", target)
	if err != nil {
		t.Fatal(err)
	}
	// dial by name, not ID
	conn, _, err := dialBridge(t, srv, h.cfg.BasePath, svc.Name, token)
	if err != nil {
		t.Fatalf("dial by name: %v", err)
	}
	defer conn.Close()
	if err := conn.WriteMessage(websocket.BinaryMessage, []byte("by-name")); err != nil {
		t.Fatal(err)
	}
	conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	_, got, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(got) != "by-name" {
		t.Errorf("echo got %q", got)
	}
}
