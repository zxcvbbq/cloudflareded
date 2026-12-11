package servicehub

import (
	"crypto/rand"
	"encoding/base64"
	"io"
	"mime"
	"net"
	"net/http"
	"path"
	"regexp"
	"strings"
	"sync"

	"github.com/rs/zerolog"
)

// Hub is the single origin served through the tunnel. It routes
// /<BasePath>/... to the panel, service bridges, files and exec APIs.
type Hub struct {
	cfg    Config
	secret *Secret
	log    *zerolog.Logger

	sessions   *sessionStore
	limiter    *loginLimiter
	tokenStore *tokenStore
	registry   *registry

	// forbiddenPort is the hub's own loopback port; dialing it from the
	// TCP bridge is refused to prevent hub-in-hub loops.
	forbiddenPort   int
	forbiddenPortMu sync.Mutex

	tunnelHostname string

	mux *http.ServeMux
}

func New(cfg Config, sec *Secret, log *zerolog.Logger) *Hub {
	cfg = cfg.withDefaults()
	if sec.TokenHeader != "" {
		cfg.TokenHeader = sec.TokenHeader
	}
	h := &Hub{
		cfg:        cfg,
		secret:     sec,
		log:        log,
		sessions:   newSessionStore(),
		limiter:    newLoginLimiter(),
		tokenStore: newTokenStore(),
		registry:   newRegistry(),
		mux:        http.NewServeMux(),
	}
	h.routes()
	return h
}

// SetTunnelHostname records the public tunnel URL host (e.g.
// "word-word-word.trycloudflare.com") for generating client links.
func (h *Hub) SetTunnelHostname(urlHost string) {
	h.tunnelHostname = strings.TrimPrefix(urlHost, "https://")
}

func (h *Hub) setForbiddenPort(port int) {
	h.forbiddenPortMu.Lock()
	h.forbiddenPort = port
	h.forbiddenPortMu.Unlock()
}

func (h *Hub) forbidden() int {
	h.forbiddenPortMu.Lock()
	defer h.forbiddenPortMu.Unlock()
	return h.forbiddenPort
}

// handler returns the base handler without the base-path strip, for tests
// that mount the hub directly.
func (h *Hub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	rest, ok := stripBase(r.URL.Path, h.cfg.BasePath)
	if !ok {
		// Not ours: behave like an empty origin.
		http.NotFound(w, r)
		return
	}
	if rest == "" {
		rest = "/"
	}
	r.URL.Path = rest
	h.mux.ServeHTTP(w, r)
}

func stripBase(p, base string) (string, bool) {
	clean := path.Clean("/" + p)
	prefix := "/" + base
	if clean == prefix {
		return "", true
	}
	if strings.HasPrefix(clean, prefix+"/") {
		return clean[len(prefix):], true
	}
	return "", false
}

func randToken(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err) // crypto/rand failure is unrecoverable
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

func (h *Hub) writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	if code == http.StatusNoContent {
		return
	}
	if err := writeJSONBody(w, v); err != nil {
		h.log.Error().Err(err).Msg("write json")
	}
}

func (h *Hub) limitBodyRead(r *http.Request) io.Reader {
	return http.MaxBytesReader(nil, r.Body, h.cfg.MaxBody)
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

var metaRe = regexp.MustCompile(`<meta name="` + regexp.QuoteMeta(`cfded-csrf`) + `" content="([^"]*)"`)

// helpers used by tests
func readAll(t interface {
	Errorf(string, ...any)
	Fatalf(string, ...any)
}, resp *http.Response) string {
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return string(b)
}

func extractMeta(t interface {
	Errorf(string, ...any)
	Fatalf(string, ...any)
}, body, name string) string {
	m := metaRe.FindStringSubmatch(body)
	if len(m) < 2 {
		return ""
	}
	return m[1]
}

func mustRequestWith(t interface {
	Errorf(string, ...any)
	Fatalf(string, ...any)
}, url string, c *http.Cookie) *http.Request {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		t.Fatalf("req: %v", err)
	}
	req.AddCookie(c)
	return req
}

func contentTypeOf(name string) string {
	return mime.TypeByExtension(path.Ext(name))
}

// SetForbiddenPort records the hub's own listener port so the TCP bridge
// refuses to dial itself.
func (h *Hub) SetForbiddenPort(port int) {
	h.setForbiddenPort(port)
}
