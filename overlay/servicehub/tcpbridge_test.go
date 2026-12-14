package servicehub

import (
	"bufio"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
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

// A quiet client that still answers pings must never be closed: silence is not
// death, so the bridge has to outlive the probe window.
func TestServeTCPBridgeSurvivesQuietClient(t *testing.T) {
	h, srv := newTestHubWith(t, Config{BridgeProbe: 150 * time.Millisecond})
	target, stop := echoServer(t)
	defer stop()
	svc, token, err := h.AddTCP("echo", target)
	if err != nil {
		t.Fatal(err)
	}
	conn, _, err := dialBridge(t, srv, h.cfg.BasePath, svc.ID, token)
	if err != nil {
		t.Fatalf("dial with token: %v", err)
	}
	defer conn.Close()

	// A live client reads continuously, which is what answers the pings.
	msgs := make(chan string, 8)
	go func() {
		defer close(msgs)
		for {
			conn.SetReadDeadline(time.Now().Add(5 * time.Second))
			_, b, err := conn.ReadMessage()
			if err != nil {
				return
			}
			msgs <- string(b)
		}
	}()

	// Several probe windows pass in silence.
	time.Sleep(time.Second)

	if err := conn.WriteMessage(websocket.BinaryMessage, []byte("alive")); err != nil {
		t.Fatalf("write after idle: %v", err)
	}
	select {
	case got, ok := <-msgs:
		if !ok {
			t.Fatal("bridge closed a client that was answering pings")
		}
		if got != "alive" {
			t.Errorf("echo got %q, want %q", got, "alive")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("echo did not come back after the idle period")
	}
}

// A client that stops answering pings is gone for good: the bridge must reap
// itself instead of holding the goroutines and fds forever.
func TestServeTCPBridgeReapsDeadClient(t *testing.T) {
	h, srv := newTestHubWith(t, Config{BridgeProbe: 200 * time.Millisecond})
	target, stop := echoServer(t)
	defer stop()
	svc, token, err := h.AddTCP("echo", target)
	if err != nil {
		t.Fatal(err)
	}

	// A raw socket that completes the upgrade and then never reads or writes
	// again: the hub's ping goes unanswered, like a NAT-dropped flow.
	raw, br := rawBridge(t, srv, h.cfg.BasePath, svc.ID, token)
	defer raw.Close()

	raw.SetReadDeadline(time.Now().Add(5 * time.Second))
	buf := make([]byte, 512)
	for {
		if _, err := br.Read(buf); err != nil {
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				t.Fatal("hub kept a dead bridge open")
			}
			return // closed: reaped
		}
	}
}

// rawBridge upgrades by hand over plain TCP and returns the socket plus a
// reader positioned after the handshake response.
func rawBridge(t *testing.T, srv *httptest.Server, basePath, svcID, token string) (net.Conn, *bufio.Reader) {
	t.Helper()
	host := strings.TrimPrefix(srv.URL, "http://")
	conn, err := net.Dial("tcp", host)
	if err != nil {
		t.Fatal(err)
	}
	req := "GET /" + basePath + "/tcp/" + svcID + " HTTP/1.1\r\n" +
		"Host: " + host + "\r\n" +
		"Upgrade: websocket\r\n" +
		"Connection: Upgrade\r\n" +
		"Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\n" +
		"Sec-WebSocket-Version: 13\r\n" +
		"X-Session-Id: " + token + "\r\n\r\n"
	if _, err := conn.Write([]byte(req)); err != nil {
		conn.Close()
		t.Fatal(err)
	}
	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, nil)
	if err != nil {
		conn.Close()
		t.Fatalf("handshake: %v", err)
	}
	if resp.StatusCode != http.StatusSwitchingProtocols {
		conn.Close()
		t.Fatalf("handshake status = %d, want 101", resp.StatusCode)
	}
	return conn, br
}

// The mirror of the http case: a name that resolves to an http connection is
// not bridgeable, and "no such connection" hides the reason.
func TestServeTCPRejectsHTTPConnection(t *testing.T) {
	h, srv := newTestHub(t)
	_, originURL := originSetup(t)
	svc, token, err := h.AddHTTP("web", "http://"+originURL.Host)
	if err != nil {
		t.Fatal(err)
	}
	conn, resp, err := dialBridge(t, srv, h.cfg.BasePath, svc.Name, token)
	if err == nil {
		conn.Close()
		t.Fatal("upgraded a bridge to an http connection")
	}
	if resp == nil {
		t.Fatal("no response from a refused upgrade")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", resp.StatusCode)
	}
	if body := string(readBody(t, resp)); !strings.Contains(body, "http") {
		t.Errorf("body = %q, want the kind named", body)
	}
}
