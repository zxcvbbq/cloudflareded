package servicehub

import (
	"net/http"
	"net/url"
	"testing"
)

func TestBuildPasswordOverridesSecretFile(t *testing.T) {
	old := BuildPassword
	BuildPassword = "build-fixed-password"
	t.Cleanup(func() { BuildPassword = old })

	h, srv := newTestHub(t) // secret file verifier is for "testpw"
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

	// Build password works.
	resp, err := client.PostForm(srv.URL+"/"+h.cfg.BasePath+"/login", url.Values{"password": {"build-fixed-password"}})
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 303 {
		t.Errorf("build password status = %d, want 303", resp.StatusCode)
	}

	// Secret-file password no longer accepted.
	resp2, err := client.PostForm(srv.URL+"/"+h.cfg.BasePath+"/login", url.Values{"password": {"testpw"}})
	if err != nil {
		t.Fatal(err)
	}
	resp2.Body.Close()
	if resp2.StatusCode != 401 {
		t.Errorf("old password status = %d, want 401", resp2.StatusCode)
	}
}
