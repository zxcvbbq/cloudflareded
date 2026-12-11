package servicehub

import (
	"errors"
	"io"
	"net"
	"net/http"
	"strconv"

	"github.com/gorilla/websocket"
)

// serveTCP bridges a WebSocket (from `cloudflared access tcp` or the panel)
// to a raw TCP target on the remote host. Auth: per-service token header or
// an admin session cookie.
func (h *Hub) serveTCP(w http.ResponseWriter, r *http.Request, svcID string) {
	// Clients address services by name (the generated link) or by ID.
	svc, ok := h.lookupTCP(svcID)
	if !ok {
		if id, _, named := h.lookupByName(svcID); named {
			svc, ok = h.lookupTCP(id)
		}
	}
	if !ok {
		h.writeJSON(w, http.StatusNotFound, map[string]string{"error": "no such connection"})
		return
	}
	if !h.bridgeAuth(r, svc.ID) {
		h.writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	if targetHost, targetPort, err := net.SplitHostPort(svc.Target); err == nil &&
		isLoopbackHost(targetHost) && targetPort == strconv.Itoa(h.forbidden()) {
		h.writeJSON(w, http.StatusBadRequest, map[string]string{"error": "target forbidden"})
		return
	}

	up := websocket.Upgrader{
		ReadBufferSize:  32 << 10,
		WriteBufferSize: 32 << 10,
	}
	ws, err := up.Upgrade(w, r, nil)
	if err != nil {
		return // Upgrade already replied
	}
	defer ws.Close()

	origin, err := net.Dial("tcp", svc.Target)
	if err != nil {
		ws.WriteMessage(websocket.CloseMessage,
			websocket.FormatCloseMessage(websocket.CloseGoingAway, "dial failed"))
		return
	}
	defer origin.Close()

	done := make(chan struct{}, 2)
	go wsToTCP(ws, origin, done)
	go tcpToWS(origin, ws, done)
	<-done
	<-done
}

// bridgeAuth accepts either the per-service token or a logged-in session.
func (h *Hub) bridgeAuth(r *http.Request, svcID string) bool {
	if tok := r.Header.Get(h.cfg.TokenHeader); tok != "" && h.tokenStore.check(svcID, tok) {
		return true
	}
	return h.loggedIn(r)
}

func isLoopbackHost(host string) bool {
	ip := net.ParseIP(host)
	if ip != nil {
		return ip.IsLoopback()
	}
	return host == "localhost"
}


func wsToTCP(ws *websocket.Conn, dst net.Conn, done chan<- struct{}) {
	defer func() { done <- struct{}{} }()
	for {
		mt, data, err := ws.ReadMessage()
		if err != nil {
			return
		}
		if mt != websocket.BinaryMessage {
			continue
		}
		if _, err := dst.Write(data); err != nil {
			return
		}
	}
}

func tcpToWS(src net.Conn, ws *websocket.Conn, done chan<- struct{}) {
	defer func() { done <- struct{}{} }()
	buf := make([]byte, 32<<10)
	for {
		n, err := src.Read(buf)
		if n > 0 {
			if werr := ws.WriteMessage(websocket.BinaryMessage, buf[:n]); werr != nil {
				return
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				// Origin closed: tell the eyeball side politely.
				ws.WriteMessage(websocket.CloseMessage,
					websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
			}
			return
		}
	}
}
