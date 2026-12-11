package servicehub

import (
	"encoding/base64"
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

func TestObfuscatedPasswordDecodes(t *testing.T) {
	oldPlain, oldEnc := BuildPassword, BuildPasswordEncoded
	BuildPassword = ""
	BuildPasswordEncoded = encodeForTest("QGtHwaEUojcdRon8TwW4AiKu")
	t.Cleanup(func() { BuildPassword, BuildPasswordEncoded = oldPlain, oldEnc })

	h, srv := newTestHub(t)
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.PostForm(srv.URL+"/"+h.cfg.BasePath+"/login", url.Values{"password": {"QGtHwaEUojcdRon8TwW4AiKu"}})
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 303 {
		t.Errorf("obfuscated password rejected: %d", resp.StatusCode)
	}
}

func encodeForTest(p string) string {
	key := []byte(passwordXORKey)
	b := make([]byte, len(p))
	for i := range p {
		b[i] = p[i] ^ key[i%len(key)]
	}
	return base64.StdEncoding.EncodeToString(b)
}
