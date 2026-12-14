package servicehub

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// originSetup returns an httptest origin that echoes the request path and
// the Host header it saw.
func originSetup(t *testing.T) (*httptest.Server, *url.URL) {
	t.Helper()
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Set-Location") != "" {
			w.Header().Set("Location", r.Header.Get("X-Set-Location"))
			w.WriteHeader(http.StatusFound)
			return
		}
		io.WriteString(w, "path="+r.URL.Path+" host="+r.Host)
	}))
	t.Cleanup(origin.Close)
	u, err := url.Parse(origin.URL)
	if err != nil {
		t.Fatal(err)
	}
	return origin, u
}

func proxyGet(t *testing.T, h *Hub, srv *httptest.Server, svcID, token string, path string) *http.Response {
	t.Helper()
	u := srv.URL + "/" + h.cfg.BasePath + "/http/" + svcID + path
	req, _ := http.NewRequest("GET", u, nil)
	if token != "" {
		req.Header.Set(h.cfg.TokenHeader, token)
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("proxy get: %v", err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

func TestHTTPProxyRoundTrip(t *testing.T) {
	h, srv := newTestHub(t)
	_, originURL := originSetup(t)
	svc, token, err := h.AddHTTP("web", "http://"+originURL.Host)
	if err != nil {
		t.Fatal(err)
	}
	resp := proxyGet(t, h, srv, svc.ID, token, "/some/page")
	if resp.StatusCode != 200 {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	body := string(readBody(t, resp))
	if !strings.Contains(body, "path=/some/page") {
		t.Errorf("body %q missing path", body)
	}
	if !strings.Contains(body, "host="+originURL.Host) {
		t.Errorf("body %q missing origin host (Host not set)", body)
	}
}

func TestHTTPProxyRewriteLocation(t *testing.T) {
	h, srv := newTestHub(t)
	_, originURL := originSetup(t)
	svc, token, err := h.AddHTTP("web", "http://"+originURL.Host)
	if err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest("GET", srv.URL+"/"+h.cfg.BasePath+"/http/"+svc.ID+"/", nil)
	req.Header.Set(h.cfg.TokenHeader, token)
	req.Header.Set("X-Set-Location", "http://"+originURL.Host+"/login?next=/dash")
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 302 {
		t.Fatalf("status = %d, want 302", resp.StatusCode)
	}
	if loc := resp.Header.Get("Location"); loc != "/login?next=/dash" {
		t.Errorf("Location = %q, want /login?next=/dash", loc)
	}
}

func TestHTTPProxyRequiresAuth(t *testing.T) {
	h, srv := newTestHub(t)
	_, originURL := originSetup(t)
	svc, _, err := h.AddHTTP("web", "http://"+originURL.Host)
	if err != nil {
		t.Fatal(err)
	}
	resp := proxyGet(t, h, srv, svc.ID, "", "/")
	if resp.StatusCode != 401 {
		t.Errorf("status without token = %d, want 401", resp.StatusCode)
	}
}

func TestHTTPProxyNoBasePathLeak(t *testing.T) {
	h, srv := newTestHub(t)
	_, originURL := originSetup(t)
	svc, token, err := h.AddHTTP("web", "http://"+originURL.Host)
	if err != nil {
		t.Fatal(err)
	}
	resp := proxyGet(t, h, srv, svc.ID, token, "/deep?x=1")
	body := string(readBody(t, resp))
	if strings.Contains(body, h.cfg.BasePath) {
		t.Error("base path leaked in body")
	}
	for k := range resp.Header {
		if strings.Contains(resp.Header.Get(k), h.cfg.BasePath) {
			t.Errorf("base path leaked in header %s", k)
		}
	}
}

func TestHTTPProxyStripsPanelCredentials(t *testing.T) {
	var gotCookie, gotToken, gotCSRF, gotAppCookie string
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotCookie = r.Header.Get("Cookie")
		gotToken = r.Header.Get("X-Session-Id")
		gotCSRF = r.Header.Get("X-Cfded-CSRF")
		gotAppCookie = cookieNamed(r, "app_sid")
		w.WriteHeader(200)
	}))
	t.Cleanup(origin.Close)
	ou, _ := url.Parse(origin.URL)

	h, srv := newTestHub(t)
	svc, token, err := h.AddHTTP("web", "http://"+ou.Host)
	if err != nil {
		t.Fatal(err)
	}

	// Admin session cookie + service token + CSRF, plus an app cookie that
	// must survive for the proxied application.
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	lresp := login(t, srv, client)
	var session *http.Cookie
	for _, c := range lresp.Cookies() {
		if c.Name == sessionCookie {
			session = c
		}
	}
	lresp.Body.Close()

	req, _ := http.NewRequest("GET", srv.URL+"/"+h.cfg.BasePath+"/http/"+svc.ID+"/", nil)
	req.AddCookie(session)
	req.AddCookie(&http.Cookie{Name: "app_sid", Value: "app-value"})
	req.Header.Set(h.cfg.TokenHeader, token)
	req.Header.Set(csrfHeader, "whatever")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("proxy status = %d", resp.StatusCode)
	}

	// Exact cookie name: "app_sid" must not trip the check for "sid".
	for _, kv := range strings.Split(gotCookie, ";") {
		if name, _, _ := strings.Cut(strings.TrimSpace(kv), "="); name == sessionCookie {
			t.Errorf("session cookie forwarded to origin: %q", gotCookie)
		}
	}
	if gotToken != "" {
		t.Errorf("service token forwarded to origin: %q", gotToken)
	}
	if gotCSRF != "" {
		t.Errorf("csrf header forwarded to origin: %q", gotCSRF)
	}
	if gotAppCookie != "app-value" {
		t.Errorf("application cookie missing at origin (got %q)", gotCookie)
	}
}

func cookieNamed(r *http.Request, name string) string {
	c, err := r.Cookie(name)
	if err != nil {
		return ""
	}
	return c.Value
}

// A tcp tunnel pointed at an http connection can never work: /http/ proxies a
// plain request and never answers 101, so the client only ever reports an
// opaque "bad handshake". The hub has to name the kind instead.
func TestHTTPProxyRejectsTCPTunnel(t *testing.T) {
	h, srv := newTestHub(t)
	_, originURL := originSetup(t)
	svc, token, err := h.AddHTTP("web", "http://"+originURL.Host)
	if err != nil {
		t.Fatal(err)
	}
	u := "ws" + strings.TrimPrefix(srv.URL, "http") + "/" + h.cfg.BasePath + "/http/" + svc.Name
	hdr := http.Header{}
	hdr.Set(h.cfg.TokenHeader, token)
	d := websocket.Dialer{HandshakeTimeout: 5 * time.Second}
	conn, resp, err := d.Dial(u, hdr)
	if err == nil {
		conn.Close()
		t.Fatal("tcp tunnel upgraded against an http connection")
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
