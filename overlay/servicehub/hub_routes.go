package servicehub

import (
	"encoding/json"
	"net/http"
	"strings"
)

func writeJSONBody(w http.ResponseWriter, v any) error {
	return json.NewEncoder(w).Encode(v)
}

// routes installs the hub surface.
func (h *Hub) routes() {
	h.mux.HandleFunc("GET /{$}", h.handleRoot)
	h.mux.HandleFunc("POST /login", h.handleLogin)
	h.mux.HandleFunc("POST /logout", h.handleLogout)
	h.mux.HandleFunc("/tcp/", h.handleTCP)
	h.mux.HandleFunc("/http/", h.handleHTTP)
	h.mux.HandleFunc("/admin/api/", h.handleAdminAPI)
	h.mux.HandleFunc("/admin/files", h.handleFilesPage)
	h.mux.HandleFunc("/admin/exec", h.handleExecPage)
	h.mux.HandleFunc("/assets/", h.handleAssets)
}

func (h *Hub) pageData(w http.ResponseWriter, r *http.Request) (pageData, *session, bool) {
	sess, ok := h.currentSession(r)
	if !ok {
		h.handleRoot(w, r)
		return pageData{}, nil, false
	}
	return pageData{BasePath: h.cfg.BasePath, CSRF: sess.csrf, TokenHeader: h.cfg.TokenHeader}, sess, true
}

func (h *Hub) handleFilesPage(w http.ResponseWriter, r *http.Request) {
	data, _, ok := h.pageData(w, r)
	if !ok {
		return
	}
	renderPage(w, pageFiles, data)
}

func (h *Hub) handleExecPage(w http.ResponseWriter, r *http.Request) {
	data, _, ok := h.pageData(w, r)
	if !ok {
		return
	}
	renderPage(w, pageExec, data)
}

func (h *Hub) handleAssets(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/assets/")
	if strings.Contains(name, "..") || name == "" {
		http.NotFound(w, r)
		return
	}
	// The login page needs only the stylesheet: everything else is for signed-in
	// pages, and an unauthenticated visitor gets no view of the app's sources.
	if !strings.HasSuffix(name, ".css") && !h.loggedIn(r) {
		http.NotFound(w, r)
		return
	}
	serveAsset(w, name)
}

func (h *Hub) handleHTTP(w http.ResponseWriter, r *http.Request) {
	svcID := strings.TrimPrefix(r.URL.Path, "/http/")
	if i := strings.IndexByte(svcID, '/'); i >= 0 {
		rest := svcID[i:]
		svcID = svcID[:i]
		// Preserve the remainder of the path for the origin.
		r.URL.Path = rest
	}
	if svcID == "" {
		h.writeJSON(w, http.StatusNotFound, map[string]string{"error": "no such connection"})
		return
	}
	h.serveHTTPProxy(w, r, svcID)
}

func (h *Hub) handleTCP(w http.ResponseWriter, r *http.Request) {
	svcID := strings.TrimPrefix(r.URL.Path, "/tcp/")
	if i := strings.IndexByte(svcID, '/'); i >= 0 {
		svcID = svcID[:i]
	}
	if svcID == "" {
		h.writeJSON(w, http.StatusNotFound, map[string]string{"error": "no such connection"})
		return
	}
	h.serveTCP(w, r, svcID)
}

func (h *Hub) handleRoot(w http.ResponseWriter, r *http.Request) {
	sess, ok := h.currentSession(r)
	if !ok {
		renderPage(w, pageLogin, pageData{BasePath: h.cfg.BasePath, TokenHeader: h.cfg.TokenHeader})
		return
	}
	renderPage(w, pageDash, pageData{BasePath: h.cfg.BasePath, CSRF: sess.csrf, TokenHeader: h.cfg.TokenHeader})
}

func (h *Hub) handleLogin(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r)
	if h.limiter.blocked(ip) {
		h.writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "slow down"})
		return
	}
	if err := r.ParseForm(); err != nil {
		h.writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad form"})
		return
	}
	password := r.PostFormValue("password")
	if !h.checkPassword(password) {
		h.limiter.recordFailure(ip)
		h.writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	h.limiter.reset(ip)
	_, value := h.sessions.newSession()
	h.setSessionCookie(w, value)
	http.Redirect(w, r, "/"+h.cfg.BasePath, http.StatusSeeOther)
}

func (h *Hub) handleLogout(w http.ResponseWriter, r *http.Request) {
	sess, ok := h.currentSession(r)
	if !ok {
		h.writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	if !h.csrfValid(r, sess) {
		h.writeJSON(w, http.StatusForbidden, map[string]string{"error": "bad csrf"})
		return
	}
	h.sessions.drop(sess.id)
	h.setSessionCookie(w, "")
	http.Redirect(w, r, "/"+h.cfg.BasePath, http.StatusSeeOther)
}

func (h *Hub) noSuchConnection(w http.ResponseWriter) {
	h.writeJSON(w, http.StatusNotFound, map[string]string{"error": "no such connection"})
}

// wrongKind answers a link whose connection belongs to the other route. The
// client reports a bare "bad handshake" for any answer that is not a 101, so
// the reason has to travel in the body and the status.
func (h *Hub) wrongKind(w http.ResponseWriter, name, kind, want string) {
	h.writeJSON(w, http.StatusBadRequest, map[string]string{
		"error": "connection " + name + " is registered as " + kind + ", not " + want,
	})
}
