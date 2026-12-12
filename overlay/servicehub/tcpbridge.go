package servicehub

import (
	"errors"
	"io"
	"net"
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
)

// Liveness of a bridge. Keepalive reaps an origin whose peer vanished, and a
// quiet bridge is pinged instead of timed out: a client that answers (or keeps
// sending) is never closed, one that has gone away is reaped so its goroutines
// and fds are freed.
const (
	originKeepAlive = 30 * time.Second
	originDialGrace = 10 * time.Second
	// One websocket frame carries at most one read buffer; without a limit a
	// single oversized frame grows unbounded in memory.
	bridgeReadLimit = 32 << 10
	// bridgeWriteWait bounds one write, so a peer that stopped reading cannot
	// pin a goroutine. A 32 KiB write needs no more than this.
	bridgeWriteWait = 2 * time.Minute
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
	ws.SetReadLimit(bridgeReadLimit)

	dialer := net.Dialer{Timeout: originDialGrace, KeepAlive: originKeepAlive}
	origin, err := dialer.Dial("tcp", svc.Target)
	if err != nil {
		ws.WriteMessage(websocket.CloseMessage,
			websocket.FormatCloseMessage(websocket.CloseGoingAway, "dial failed"))
		return
	}
	defer origin.Close()

	// touch records that the bridge moved: a data frame either way, or a pong.
	var lastSeen atomic.Int64
	touch := func() { lastSeen.Store(time.Now().UnixNano()) }
	ws.SetPongHandler(func(string) error {
		touch()
		return nil
	})
	touch()

	done := make(chan struct{}, 2)
	// closeBridge wakes both copy loops, whichever side is stuck.
	closeBridge := sync.OnceFunc(func() {
		origin.Close()
		ws.Close()
	})
	go wsToTCP(ws, origin, done, touch, closeBridge)
	go tcpToWS(origin, ws, done, touch, closeBridge)
	go watchBridge(ws, &lastSeen, done, closeBridge, h.cfg.BridgeProbe)
	// The first direction to finish ends the bridge; the deferred closes
	// unblock the other one, so a half-closed client cannot pin the pair.
	<-done
}

// watchBridge pings a bridge that has gone quiet and closes it only if the pong
// never comes back. Silence alone is never a reason to drop a connection.
func watchBridge(ws *websocket.Conn, lastSeen *atomic.Int64, done <-chan struct{}, closeBridge func(), probe time.Duration) {
	sinceSeen := func() time.Duration { return time.Since(time.Unix(0, lastSeen.Load())) }
	pongWait := probe / 2
	if pongWait <= 0 {
		pongWait = probe
	}
	ticker := time.NewTicker(pongWait / 2)
	defer ticker.Stop()
	pingPending := false
	for {
		select {
		case <-done:
			return
		case <-ticker.C:
		}
		if pingPending {
			if sinceSeen() < pongWait {
				pingPending = false // the pong landed (or data did)
				continue
			}
			closeBridge()
			return
		}
		if sinceSeen() < probe {
			continue
		}
		if err := ws.WriteControl(websocket.PingMessage, nil, time.Now().Add(pongWait)); err != nil {
			return // write side is already broken; the copy loops end it
		}
		pingPending = true
	}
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

func wsToTCP(ws *websocket.Conn, dst net.Conn, done chan<- struct{}, touch, closeBridge func()) {
	defer func() { done <- struct{}{} }()
	for {
		mt, data, err := ws.ReadMessage()
		if err != nil {
			return
		}
		if mt != websocket.BinaryMessage {
			continue
		}
		touch()
		dst.SetWriteDeadline(time.Now().Add(bridgeWriteWait))
		if _, err := dst.Write(data); err != nil {
			closeBridge()
			return
		}
	}
}

func tcpToWS(src net.Conn, ws *websocket.Conn, done chan<- struct{}, touch, closeBridge func()) {
	defer func() { done <- struct{}{} }()
	buf := make([]byte, 32<<10)
	for {
		n, err := src.Read(buf)
		if n > 0 {
			touch()
			ws.SetWriteDeadline(time.Now().Add(bridgeWriteWait))
			if werr := ws.WriteMessage(websocket.BinaryMessage, buf[:n]); werr != nil {
				closeBridge()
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
