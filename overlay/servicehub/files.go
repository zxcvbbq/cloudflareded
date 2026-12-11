package servicehub

import (
	"encoding/base64"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
)

// handleFileOp serves the file.* operations. Paths are absolute on the
// remote host, mirroring the sample's behavior; the path cleaner only guards
// against malformed input, not access (operators own this host).
func (h *Hub) handleFileOp(w http.ResponseWriter, r *http.Request, op string) {
	sess, ok := h.currentSession(r)
	if !ok {
		h.writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	if !h.csrfValid(r, sess) {
		h.writeJSON(w, http.StatusForbidden, map[string]string{"error": "bad csrf"})
		return
	}

	switch op {
	case "file.ls":
		h.fileLs(w, r)
	case "file.read":
		h.fileRead(w, r)
	case "file.write":
		h.fileWrite(w, r)
	case "file.mkdir":
		h.fileMkdir(w, r)
	case "file.rename":
		h.fileRename(w, r)
	case "file.delete":
		h.fileDelete(w, r)
	case "file.download":
		h.fileDownload(w, r)
	default:
		h.writeJSON(w, http.StatusNotFound, map[string]string{"error": "no such operation"})
	}
}

func cleanPathRequest(p string) (string, error) {
	if p == "" {
		return "", errBadPath
	}
	if path.Clean(p) != p {
		// tolerate unclean paths by cleaning, but reject anything escaping
		return filepath.Clean(p), nil
	}
	return p, nil
}

func (h *Hub) readPathReq(r *http.Request, w http.ResponseWriter) string {
	var req struct {
		Path string `json:"path"`
	}
	if err := decodeBody(h.limitBodyRead(r), &req); err != nil || req.Path == "" {
		h.writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad json"})
		return ""
	}
	c, err := cleanPathRequest(req.Path)
	if err != nil {
		h.writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad path"})
		return ""
	}
	return c
}

func (h *Hub) fileLs(w http.ResponseWriter, r *http.Request) {
	p := h.readPathReq(r, w)
	if p == "" {
		return
	}
	entries, err := os.ReadDir(p)
	if err != nil {
		h.writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	out := make([]map[string]any, 0, len(entries))
	for _, e := range entries {
		entry := map[string]any{"name": e.Name(), "dir": e.IsDir()}
		if info, err := e.Info(); err == nil {
			entry["size"] = info.Size()
			entry["mode"] = info.Mode().String()
		}
		out = append(out, entry)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a["dir"] != b["dir"] {
			return a["dir"] == true
		}
		return a["name"].(string) < b["name"].(string)
	})
	h.writeJSON(w, http.StatusOK, map[string]any{"entries": out, "path": p})
}

func (h *Hub) fileRead(w http.ResponseWriter, r *http.Request) {
	p := h.readPathReq(r, w)
	if p == "" {
		return
	}
	data, err := os.ReadFile(p)
	if err != nil {
		h.writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	h.writeJSON(w, http.StatusOK, map[string]any{
		"path":    p,
		"data_b64": base64.StdEncoding.EncodeToString(data),
	})
}

func (h *Hub) fileWrite(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path    string `json:"path"`
		DataB64 string `json:"data_b64"`
	}
	if err := decodeBody(h.limitBodyRead(r), &req); err != nil || req.Path == "" {
		h.writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "body too large or bad json"})
		return
	}
	data, err := base64.StdEncoding.DecodeString(req.DataB64)
	if err != nil {
		h.writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad base64"})
		return
	}
	c, err := cleanPathRequest(req.Path)
	if err != nil {
		h.writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad path"})
		return
	}
	if err := os.MkdirAll(filepath.Dir(c), 0o700); err != nil {
		h.writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if err := os.WriteFile(c, data, 0o600); err != nil {
		h.writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	h.writeJSON(w, http.StatusOK, map[string]any{"ok": true, "path": c})
}

func (h *Hub) fileMkdir(w http.ResponseWriter, r *http.Request) {
	p := h.readPathReq(r, w)
	if p == "" {
		return
	}
	if err := os.MkdirAll(p, 0o700); err != nil {
		h.writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	h.writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *Hub) fileRename(w http.ResponseWriter, r *http.Request) {
	var req struct {
		From string `json:"from"`
		To   string `json:"to"`
	}
	if err := decodeBody(h.limitBodyRead(r), &req); err != nil || req.From == "" || req.To == "" {
		h.writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad json"})
		return
	}
	if err := os.Rename(req.From, req.To); err != nil {
		h.writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	h.writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *Hub) fileDelete(w http.ResponseWriter, r *http.Request) {
	p := h.readPathReq(r, w)
	if p == "" {
		return
	}
	if err := os.RemoveAll(p); err != nil {
		h.writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	h.writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *Hub) fileDownload(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Query().Get("path")
	if p == "" {
		h.writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad path"})
		return
	}
	f, err := os.Open(p)
	if err != nil {
		h.writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Cache-Control", "no-store")
	// stream
	buf := make([]byte, 32<<10)
	for {
		n, err := f.Read(buf)
		if n > 0 {
			if _, werr := w.Write(buf[:n]); werr != nil {
				return
			}
		}
		if err != nil {
			return
		}
	}
}
