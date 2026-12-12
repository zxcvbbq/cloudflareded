package servicehub

import (
	"crypto/subtle"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"sync"
)

// TCPService is a connection bridging to a raw TCP target on the remote host.
type TCPService struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Target string `json:"target"`
}

// HTTPService is a connection proxying to an HTTP origin on the remote host.
type HTTPService struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	TargetURL  string `json:"target"`
	HostHeader string `json:"host_header,omitempty"`
}

func validateTCPTarget(s string) error {
	host, port, err := net.SplitHostPort(s)
	if err != nil {
		return fmt.Errorf("tcp target must be host:port")
	}
	if host == "" {
		return fmt.Errorf("tcp target host is empty")
	}
	if strings.ContainsAny(host, " \t") {
		return fmt.Errorf("tcp target host has whitespace")
	}
	p, err := strconv.Atoi(port)
	if err != nil || p < 1 || p > 65535 {
		return fmt.Errorf("tcp target port %q invalid", port)
	}
	return nil
}

func validateHTTPTarget(s string) error {
	u, err := url.Parse(s)
	if err != nil {
		return fmt.Errorf("invalid url: %w", err)
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("http target must be http(s)://host[:port]")
	}
	return nil
}

// validateName keeps connection names addressable in a URL path and safe to
// paste into the shell command the panel generates.
func validateName(name string) error {
	if name == "" || len(name) > 64 {
		return fmt.Errorf("connection name must be 1-64 characters")
	}
	for _, r := range name {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '_' || r == '-' {
			continue
		}
		return fmt.Errorf("connection name may only use letters, digits, dot, dash and underscore")
	}
	return nil
}

type registry struct {
	mu   sync.Mutex
	tcp  map[string]*TCPService
	http map[string]*HTTPService
}

func newRegistry() *registry {
	return &registry{tcp: map[string]*TCPService{}, http: map[string]*HTTPService{}}
}

func (h *Hub) AddTCP(name, target string) (*TCPService, string, error) {
	if err := validateTCPTarget(target); err != nil {
		return nil, "", err
	}
	if err := validateName(name); err != nil {
		return nil, "", err
	}
	h.registry.mu.Lock()
	defer h.registry.mu.Unlock()
	for _, s := range h.registry.tcp {
		if s.Name == name {
			return nil, "", fmt.Errorf("connection %q already exists", name)
		}
	}
	svc := &TCPService{ID: randToken(6), Name: name, Target: target}
	h.registry.tcp[svc.ID] = svc
	token := h.tokenStore.issue(svc.ID)
	return svc, token, nil
}

func (h *Hub) AddHTTP(name, targetURL string) (*HTTPService, string, error) {
	if err := validateHTTPTarget(targetURL); err != nil {
		return nil, "", err
	}
	if err := validateName(name); err != nil {
		return nil, "", err
	}
	h.registry.mu.Lock()
	defer h.registry.mu.Unlock()
	for _, s := range h.registry.http {
		if s.Name == name {
			return nil, "", fmt.Errorf("connection %q already exists", name)
		}
	}
	svc := &HTTPService{ID: randToken(6), Name: name, TargetURL: targetURL}
	h.registry.http[svc.ID] = svc
	token := h.tokenStore.issue(svc.ID)
	return svc, token, nil
}

func (h *Hub) RemoveService(id string) {
	h.registry.mu.Lock()
	delete(h.registry.tcp, id)
	delete(h.registry.http, id)
	h.registry.mu.Unlock()
	h.tokenStore.revoke(id)
}

func (h *Hub) ListServices() []any {
	h.registry.mu.Lock()
	defer h.registry.mu.Unlock()
	out := make([]any, 0, len(h.registry.tcp)+len(h.registry.http))
	for _, s := range h.registry.tcp {
		out = append(out, map[string]any{
			"id": s.ID, "name": s.Name, "target": s.Target, "type": "tcp",
		})
	}
	for _, s := range h.registry.http {
		out = append(out, map[string]any{
			"id": s.ID, "name": s.Name, "target": s.TargetURL, "type": "http",
			"host_header": s.HostHeader,
		})
	}
	return out
}

func (h *Hub) lookupTCP(id string) (*TCPService, bool) {
	h.registry.mu.Lock()
	defer h.registry.mu.Unlock()
	s, ok := h.registry.tcp[id]
	return s, ok
}

func (h *Hub) lookupHTTP(id string) (*HTTPService, bool) {
	h.registry.mu.Lock()
	defer h.registry.mu.Unlock()
	s, ok := h.registry.http[id]
	return s, ok
}

func (h *Hub) lookupByName(name string) (id string, kind string, ok bool) {
	h.registry.mu.Lock()
	defer h.registry.mu.Unlock()
	for id, s := range h.registry.tcp {
		if s.Name == name {
			return id, "tcp", true
		}
	}
	for id, s := range h.registry.http {
		if s.Name == name {
			return id, "http", true
		}
	}
	return "", "", false
}

// tokenStore issues and revokes per-service bearer tokens.
type tokenStore struct {
	mu     sync.Mutex
	tokens map[string]string
}

func newTokenStore() *tokenStore {
	return &tokenStore{tokens: map[string]string{}}
}

func (t *tokenStore) issue(serviceID string) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	tok := randToken(32)
	t.tokens[serviceID] = tok
	return tok
}

func (t *tokenStore) revoke(serviceID string) {
	t.mu.Lock()
	delete(t.tokens, serviceID)
	t.mu.Unlock()
}

func (t *tokenStore) check(serviceID, token string) bool {
	t.mu.Lock()
	want, ok := t.tokens[serviceID]
	t.mu.Unlock()
	if !ok {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(token), []byte(want)) == 1
}

func (h *Hub) RevokeToken(serviceID string) {
	h.tokenStore.revoke(serviceID)
}
