package servicehub

import (
	"encoding/json"
	"net/http"
	"strings"
)

// handleAdminAPI dispatches the session+CSRF-protected admin JSON API.
func (h *Hub) handleAdminAPI(w http.ResponseWriter, r *http.Request) {
	sess, ok := h.currentSession(r)
	if !ok {
		h.writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	if !h.csrfValid(r, sess) {
		h.writeJSON(w, http.StatusForbidden, map[string]string{"error": "bad csrf"})
		return
	}
	_ = h.limitBodyRead(r)

	op := strings.TrimPrefix(r.URL.Path, "/admin/api/")
	switch {
	case op == "services" && r.Method == http.MethodGet:
		h.writeJSON(w, http.StatusOK, map[string]any{"services": h.ListServices()})
	case op == "service.update" && r.Method == http.MethodPost:
		h.adminServiceUpdate(w, r)
	case op == "service.remove" && r.Method == http.MethodPost:
		h.adminServiceRemove(w, r)
	case op == "service.revoke" && r.Method == http.MethodPost:
		h.adminServiceRevoke(w, r)
	case op == "service.rotate" && r.Method == http.MethodPost:
		h.adminServiceRotate(w, r)
	case strings.HasPrefix(op, "file.") && fileOpMethodOK(op, r.Method):
		h.handleFileOp(w, r, op)
	case op == "exec" && r.Method == http.MethodPost:
		h.handleExec(w, r)
	default:
		h.writeJSON(w, http.StatusNotFound, map[string]string{"error": "no such operation"})
	}
}

// fileOpMethodOK keeps GET for the read-only operations only; everything
// else must be POST so it goes through the CSRF check.
func fileOpMethodOK(op, method string) bool {
	if method == http.MethodPost {
		return true
	}
	if method != http.MethodGet {
		return false
	}
	return op == "file.download" || op == "file.ls"
}

func (h *Hub) adminServiceUpdate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Type       string `json:"type"`
		ID         string `json:"id"`
		Name       string `json:"name"`
		Target     string `json:"target"`
		HostHeader string `json:"host_header"`
	}
	if err := json.NewDecoder(h.limitBodyRead(r)).Decode(&req); err != nil {
		h.writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad json"})
		return
	}
	switch req.Type {
	case "tcp":
		svc, token, err := h.AddTCP(req.Name, req.Target)
		if err != nil {
			h.writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		h.writeJSON(w, http.StatusOK, map[string]any{"service": svc, "token": token})
	case "http":
		svc, token, err := h.AddHTTP(req.Name, req.Target)
		if err != nil {
			h.writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if req.HostHeader != "" {
			svc.HostHeader = req.HostHeader
		}
		h.writeJSON(w, http.StatusOK, map[string]any{"service": svc, "token": token})
	default:
		h.writeJSON(w, http.StatusBadRequest, map[string]string{"error": "type must be tcp or http"})
	}
}

func (h *Hub) adminServiceRemove(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(h.limitBodyRead(r)).Decode(&req); err != nil || req.ID == "" {
		h.writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad json"})
		return
	}
	h.RemoveService(req.ID)
	h.writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *Hub) adminServiceRevoke(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(h.limitBodyRead(r)).Decode(&req); err != nil || req.ID == "" {
		h.writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad json"})
		return
	}
	h.RevokeToken(req.ID)
	h.writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// adminServiceRotate replaces a connection's token, keeping the connection.
func (h *Hub) adminServiceRotate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(h.limitBodyRead(r)).Decode(&req); err != nil || req.ID == "" {
		h.writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad json"})
		return
	}
	if _, ok := h.lookupTCP(req.ID); !ok {
		if _, ok := h.lookupHTTP(req.ID); !ok {
			h.noSuchConnection(w)
			return
		}
	}
	h.writeJSON(w, http.StatusOK, map[string]any{"token": h.tokenStore.issue(req.ID)})
}
