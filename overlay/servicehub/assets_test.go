package servicehub

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestPagesRender(t *testing.T) {
	h, srv := newTestHub(t)

	// Unauthenticated: login page.
	resp, err := http.Get(srv.URL + "/" + h.cfg.BasePath + "/")
	if err != nil {
		t.Fatal(err)
	}
	body := readAll(t, resp)
	resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(body, `name="password"`) {
		t.Errorf("unauth page not login: status=%d", resp.StatusCode)
	}

	// Authenticated: dashboard with Add connection.
	api := adminSession(t, h, srv)
	dresp := api("GET", "/", nil)
	dbody := readAll(t, dresp)
	dresp.Body.Close()
	if !strings.Contains(dbody, "Add connection") {
		t.Error("dashboard missing Add connection")
	}
	if !strings.Contains(dbody, "csrf") {
		t.Error("dashboard missing csrf meta")
	}

	// Assets served.
	aresp := api("GET", "/assets/app.css", nil)
	if aresp.StatusCode != 200 {
		t.Errorf("app.css status %d", aresp.StatusCode)
	}
	ct := aresp.Header.Get("Content-Type")
	if !strings.Contains(ct, "text/css") {
		t.Errorf("app.css content-type %q", ct)
	}
	io.Copy(io.Discard, aresp.Body)
	aresp.Body.Close()

	jresp := api("GET", "/assets/app.js", nil)
	if jresp.StatusCode != 200 {
		t.Errorf("app.js status %d", jresp.StatusCode)
	}
	io.Copy(io.Discard, jresp.Body)
	jresp.Body.Close()

	// Branding-free RENDERED pages: the token header name is operator
	// config and appears in the generated client command by design; the
	// static asset branding check is TestNoBrandingInAssets.
	if strings.Contains(dbody, "cloudflared") || strings.Contains(dbody, "Cloudflare") {
		t.Error("product branding in dashboard")
	}
}

func TestNoBrandingInAssets(t *testing.T) {
	for name, content := range assetSources() {
		lower := strings.ToLower(content)
		for _, bad := range []string{"cloudflared", "hubby"} {
			if strings.Contains(lower, bad) {
				t.Errorf("asset %s contains %q", name, bad)
			}
		}
	}
}

func TestDashboardRendersTokenHeader(t *testing.T) {
	h, srv := newTestHub(t)
	api := adminSession(t, h, srv)
	resp := api("GET", "/", nil)
	body := readAll(t, resp)
	resp.Body.Close()
	if !strings.Contains(body, `name="token-header" content="X-Session-Id"`) {
		t.Errorf("dashboard missing token-header meta:\n%s", body[:min(400, len(body))])
	}
}

func TestNoBrowserStorageOfCommands(t *testing.T) {
	for name, content := range assetSources() {
		if strings.Contains(content, "sessionStorage") || strings.Contains(content, "localStorage") {
			t.Errorf("asset %s persists data in browser storage", name)
		}
	}
}

// A stranger who finds the tunnel must not be able to read the app's sources,
// and nothing served may carry a marker that identifies this tool.
func TestAssetGateAndNoBrandMarkers(t *testing.T) {
	h, srv := newTestHub(t)
	base := srv.URL + "/" + h.cfg.BasePath

	// Stylesheet is public (the login page needs it); everything else is not.
	if resp, err := http.Get(base + "/assets/app.css"); err != nil {
		t.Fatal(err)
	} else {
		resp.Body.Close()
		if resp.StatusCode != 200 {
			t.Errorf("app.css unauth status = %d, want 200", resp.StatusCode)
		}
	}
	for _, name := range []string{"/assets/app.js", "/assets/dashboard.html", "/assets/exec.html", "/assets/files.html"} {
		resp, err := http.Get(base + name)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("%s unauth status = %d, want 404", name, resp.StatusCode)
		}
	}

	api := adminSession(t, h, srv)
	if resp := api("GET", "/assets/app.js", nil); resp.StatusCode != 200 {
		t.Errorf("app.js signed-in status = %d, want 200", resp.StatusCode)
	} else {
		resp.Body.Close()
	}

	for name, body := range assetSources() {
		low := strings.ToLower(body)
		for _, marker := range []string{"cfded", "cloudflared"} {
			if strings.Contains(low, marker) {
				t.Errorf("%s carries the identifying marker %q", name, marker)
			}
		}
	}
}
