package servicehub

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// adminSession logs in and returns a request preconfigured with session+CSRF.
func adminSession(t *testing.T, h *Hub, srv *httptest.Server) func(method, path string, body any) *http.Response {
	t.Helper()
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
		t.Fatal("login failed in adminSession")
	}
	req, _ := http.NewRequest("GET", srv.URL+"/"+h.cfg.BasePath+"/", nil)
	req.AddCookie(session)
	dresp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	csrf := extractMeta(t, readAll(t, dresp), "cfded-csrf")
	dresp.Body.Close()

	return func(method, path string, body any) *http.Response {
		var rdr *strings.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rdr = strings.NewReader(string(b))
		} else {
			rdr = strings.NewReader("")
		}
		req, err := http.NewRequest(method, srv.URL+"/"+h.cfg.BasePath+path, rdr)
		if err != nil {
			t.Fatal(err)
		}
		req.AddCookie(session)
		if method == "POST" {
			req.Header.Set(csrfHeader, csrf)
			req.Header.Set("Content-Type", "application/json")
		}
		dresp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return dresp
	}
}

func TestAdminAPIRequiresSessionAndCSRF(t *testing.T) {
	h, srv := newTestHub(t)
	// No cookie.
	resp, err := http.Get(srv.URL + "/" + h.cfg.BasePath + "/admin/api/services")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 401 {
		t.Errorf("no cookie status = %d, want 401", resp.StatusCode)
	}

	// Cookie but no CSRF.
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	lresp := login(t, srv, client)
	var session *http.Cookie
	for _, c := range lresp.Cookies() {
		if c.Name == sessionCookie {
			session = c
		}
	}
	lresp.Body.Close()
	req, _ := http.NewRequest("POST", srv.URL+"/"+h.cfg.BasePath+"/admin/api/service.remove", strings.NewReader(`{"id":"x"}`))
	req.AddCookie(session)
	req.Header.Set("Content-Type", "application/json")
	resp2, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp2.Body.Close()
	if resp2.StatusCode != 403 {
		t.Errorf("no csrf status = %d, want 403", resp2.StatusCode)
	}
	_ = h
}

func TestFileLsWriteReadDelete(t *testing.T) {
	h, srv := newTestHub(t)
	api := adminSession(t, h, srv)
	dir := t.TempDir()

	// mkdir
	resp := api("POST", "/admin/api/file.mkdir", map[string]string{"path": filepath.Join(dir, "sub")})
	if resp.StatusCode != 200 {
		t.Fatalf("mkdir status %d: %s", resp.StatusCode, readAll(t, resp))
	}
	resp.Body.Close()

	// write
	data := base64.StdEncoding.EncodeToString([]byte("file-content-123"))
	resp = api("POST", "/admin/api/file.write", map[string]string{"path": filepath.Join(dir, "sub", "f.txt"), "data_b64": data})
	if resp.StatusCode != 200 {
		t.Fatalf("write status %d", resp.StatusCode)
	}
	resp.Body.Close()

	// ls
	resp = api("POST", "/admin/api/file.ls", map[string]string{"path": dir})
	if resp.StatusCode != 200 {
		t.Fatalf("ls status %d", resp.StatusCode)
	}
	var lsResp struct {
		Entries []map[string]any `json:"entries"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&lsResp); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if len(lsResp.Entries) != 1 || lsResp.Entries[0]["name"] != "sub" {
		t.Errorf("ls entries = %v", lsResp.Entries)
	}

	// read
	resp = api("POST", "/admin/api/file.read", map[string]string{"path": filepath.Join(dir, "sub", "f.txt")})
	var rd struct {
		DataB64 string `json:"data_b64"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&rd); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	got, _ := base64.StdEncoding.DecodeString(rd.DataB64)
	if string(got) != "file-content-123" {
		t.Errorf("read got %q", got)
	}

	// delete
	resp = api("POST", "/admin/api/file.delete", map[string]string{"path": filepath.Join(dir, "sub", "f.txt")})
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("delete status %d", resp.StatusCode)
	}
	if _, err := os.Stat(filepath.Join(dir, "sub", "f.txt")); !os.IsNotExist(err) {
		t.Error("file still exists after delete")
	}
}

func TestFileWriteRejectsOversize(t *testing.T) {
	h, srv := newTestHub(t)
	api := adminSession(t, h, srv)
	big := base64.StdEncoding.EncodeToString(make([]byte, h.cfg.MaxBody))
	resp := api("POST", "/admin/api/file.write", map[string]string{"path": filepath.Join(t.TempDir(), "big"), "data_b64": big})
	defer resp.Body.Close()
	if resp.StatusCode != 413 {
		t.Errorf("oversize write status = %d, want 413", resp.StatusCode)
	}
}

func TestServiceUpdateCreatesAndLists(t *testing.T) {
	h, srv := newTestHub(t)
	api := adminSession(t, h, srv)
	resp := api("POST", "/admin/api/service.update", map[string]any{"type": "tcp", "name": "mongo", "target": "127.0.0.1:27017"})
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("update status %d: %s", resp.StatusCode, readAll(t, resp))
	}
	var cr struct {
		Service map[string]any `json:"service"`
		Token   string         `json:"token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&cr); err != nil {
		t.Fatal(err)
	}
	if cr.Token == "" {
		t.Error("no token on create")
	}
	resp2 := api("GET", "/admin/api/services", nil)
	var ls struct {
		Services []map[string]any `json:"services"`
	}
	if err := json.NewDecoder(resp2.Body).Decode(&ls); err != nil {
		t.Fatal(err)
	}
	resp2.Body.Close()
	if len(ls.Services) != 1 || ls.Services[0]["name"] != "mongo" {
		t.Errorf("services = %v", ls.Services)
	}

	// remove
	resp3 := api("POST", "/admin/api/service.remove", map[string]string{"id": cr.Service["id"].(string)})
	resp3.Body.Close()
	if resp3.StatusCode != 200 {
		t.Fatalf("remove status %d", resp3.StatusCode)
	}
	if len(h.ListServices()) != 0 {
		t.Error("service not removed via API")
	}
}

func TestExecRunsAndCaptures(t *testing.T) {
	h, srv := newTestHub(t)
	api := adminSession(t, h, srv)
	resp := api("POST", "/admin/api/exec", map[string]any{"argv": []string{"sh", "-c", "echo hi"}})
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("exec status %d: %s", resp.StatusCode, readAll(t, resp))
	}
	var er struct {
		StdoutB64 string `json:"stdout_b64"`
		ExitCode  int    `json:"exit_code"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&er); err != nil {
		t.Fatal(err)
	}
	out, _ := base64.StdEncoding.DecodeString(er.StdoutB64)
	if strings.TrimSpace(string(out)) != "hi" {
		t.Errorf("stdout = %q", out)
	}
	if er.ExitCode != 0 {
		t.Errorf("exit code = %d", er.ExitCode)
	}
}

func TestExecTimeout(t *testing.T) {
	h, srv := newTestHub(t)
	// Shrink the timeout for the test.
	old := execTimeout
	execTimeout = 500 * time.Millisecond
	t.Cleanup(func() { execTimeout = old })

	api := adminSession(t, h, srv)
	start := time.Now()
	resp := api("POST", "/admin/api/exec", map[string]any{"argv": []string{"sleep", "5"}})
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("exec status %d", resp.StatusCode)
	}
	var er struct {
		ExitCode  int    `json:"exit_code"`
		StderrB64 string `json:"stderr_b64"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&er); err != nil {
		t.Fatal(err)
	}
	if time.Since(start) > 3*time.Second {
		t.Error("exec did not time out promptly")
	}
	if er.ExitCode == 0 {
		t.Error("timed-out exec reported success")
	}
}

func TestFileDownload(t *testing.T) {
	h, srv := newTestHub(t)
	api := adminSession(t, h, srv)
	dir := t.TempDir()
	p := filepath.Join(dir, "dl.bin")
	if err := os.WriteFile(p, []byte("download-me"), 0o600); err != nil {
		t.Fatal(err)
	}
	resp := api("GET", fmt.Sprintf("/admin/api/file.download?path=%s", urlQueryEscape(p)), nil)
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("download status %d", resp.StatusCode)
	}
	if got := string(readBody(t, resp)); got != "download-me" {
		t.Errorf("download got %q", got)
	}
}

func TestFileDownloadRequiresSessionNotServiceToken(t *testing.T) {
	h, srv := newTestHub(t)
	// A valid service token must NOT authorize file download.
	_, token, err := h.AddTCP("mongo", "127.0.0.1:27017")
	if err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest("GET", srv.URL+"/"+h.cfg.BasePath+"/admin/api/file.download?path=/etc/passwd", nil)
	req.Header.Set(h.cfg.TokenHeader, token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 401 {
		t.Errorf("download with service token status = %d, want 401", resp.StatusCode)
	}
}
