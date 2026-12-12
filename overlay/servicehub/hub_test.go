package servicehub

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func newTestHub(t *testing.T) (*Hub, *httptest.Server) {
	return newTestHubWith(t, Config{})
}

// newTestHubWith builds a hub on top of cfg's overrides.
func newTestHubWith(t *testing.T, cfg Config) (*Hub, *httptest.Server) {
	t.Helper()
	cfg.BasePath = "testbase123"
	cfg.TokenHeader = "X-Session-Id"
	cfg.MaxBody = 1 << 20
	h := New(cfg, NewTestSecret(t), NewTestLogger())
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return h, srv
}

func login(t *testing.T, srv *httptest.Server, client *http.Client) *http.Response {
	t.Helper()
	form := url.Values{"password": {"testpw"}}
	resp, err := client.PostForm(srv.URL+"/testbase123/login", form)
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	return resp
}

func TestLoginWrongPassword(t *testing.T) {
	_, srv := newTestHub(t)
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	form := url.Values{"password": {"nope"}}
	resp, err := client.PostForm(srv.URL+"/testbase123/login", form)
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 401 {
		t.Errorf("status = %d, want 401", resp.StatusCode)
	}
	for _, c := range resp.Cookies() {
		if c.Name == sessionCookie && c.Value != "" {
			t.Error("cookie set on failed login")
		}
	}
}

func TestLoginSetsSignedCookieAndCSRF(t *testing.T) {
	h, srv := newTestHub(t)
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp := login(t, srv, client)
	resp.Body.Close()
	if resp.StatusCode != 303 {
		t.Errorf("status = %d, want 303 redirect", resp.StatusCode)
	}
	var session *http.Cookie
	for _, c := range resp.Cookies() {
		if c.Name == sessionCookie && c.Value != "" {
			session = c
		}
	}
	if session == nil {
		t.Fatal("no session cookie after login")
	}
	if !session.Secure || session.SameSite != http.SameSiteStrictMode {
		t.Errorf("cookie flags: secure=%v same=%v", session.Secure, session.SameSite)
	}

	// Authenticated dashboard must render CSRF meta.
	req, _ := http.NewRequest("GET", srv.URL+"/testbase123/", nil)
	req.AddCookie(session)
	resp2, err := client.Do(req)
	if err != nil {
		t.Fatalf("dashboard: %v", err)
	}
	defer resp2.Body.Close()
	body := readAll(t, resp2)
	if resp2.StatusCode != 200 {
		t.Errorf("dashboard status = %d", resp2.StatusCode)
	}
	csrf := extractMeta(t, body, "csrf")
	if csrf == "" {
		t.Fatal("no csrf meta in dashboard")
	}
	if !h.loggedIn(mustRequestWith(t, srv.URL+"/testbase123/", session)) {
		t.Error("loggedIn returned false for valid session")
	}
}

func TestCSRFRequiredOnPOST(t *testing.T) {
	_, srv := newTestHub(t)
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp := login(t, srv, client)
	var session *http.Cookie
	for _, c := range resp.Cookies() {
		if c.Name == sessionCookie {
			session = c
		}
	}
	resp.Body.Close()
	req, _ := http.NewRequest("POST", srv.URL+"/testbase123/logout", nil)
	req.AddCookie(session)
	resp2, err := client.Do(req)
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	defer resp2.Body.Close()
	if resp2.StatusCode != 403 {
		t.Errorf("POST without CSRF status = %d, want 403", resp2.StatusCode)
	}
}

func TestUnknownPath404(t *testing.T) {
	_, srv := newTestHub(t)
	resp, err := http.Get(srv.URL + "/testbase123/nope")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 404 {
		t.Errorf("status = %d, want 404", resp.StatusCode)
	}
}

func TestRateLimit(t *testing.T) {
	_, srv := newTestHub(t)
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	form := url.Values{"password": {"nope"}}
	var last int
	for i := 0; i < 8; i++ {
		resp, err := client.PostForm(srv.URL+"/testbase123/login", form)
		if err != nil {
			t.Fatalf("login %d: %v", i, err)
		}
		last = resp.StatusCode
		resp.Body.Close()
	}
	if last != 429 {
		t.Errorf("status after burst = %d, want 429", last)
	}
}

func readBody(t interface {
	Errorf(string, ...any)
	Fatalf(string, ...any)
}, resp *http.Response) []byte {
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return b
}

func urlQueryEscape(s string) string {
	return strings.ReplaceAll(url.QueryEscape(s), "+", "%20")
}

func TestLogoutViaFormFieldInvalidatesSession(t *testing.T) {
	h, srv := newTestHub(t)
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp := login(t, srv, client)
	var session *http.Cookie
	for _, c := range resp.Cookies() {
		if c.Name == sessionCookie {
			session = c
		}
	}
	resp.Body.Close()
	if session == nil {
		t.Fatal("no session")
	}
	// Get the CSRF token the form would carry.
	req, _ := http.NewRequest("GET", srv.URL+"/"+h.cfg.BasePath+"/", nil)
	req.AddCookie(session)
	dresp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	csrf := extractMeta(t, readAll(t, dresp), "csrf")
	dresp.Body.Close()

	// Post logout exactly like the HTML form: csrf in the body, no header.
	form := url.Values{"csrf": {csrf}}
	lreq, _ := http.NewRequest("POST", srv.URL+"/"+h.cfg.BasePath+"/logout", strings.NewReader(form.Encode()))
	lreq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	lreq.AddCookie(session)
	lresp, err := client.Do(lreq)
	if err != nil {
		t.Fatal(err)
	}
	lresp.Body.Close()
	if lresp.StatusCode != 303 {
		t.Fatalf("logout status = %d, want 303", lresp.StatusCode)
	}

	// Old cookie must be dead.
	req2, _ := http.NewRequest("GET", srv.URL+"/"+h.cfg.BasePath+"/", nil)
	req2.AddCookie(session)
	dresp2, err := client.Do(req2)
	if err != nil {
		t.Fatal(err)
	}
	body := readAll(t, dresp2)
	dresp2.Body.Close()
	if !strings.Contains(body, `name="password"`) {
		t.Error("old session still works after logout")
	}
}
