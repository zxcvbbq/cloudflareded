// Package dohresolver resolves hostnames over DNS-over-HTTPS so the agent
// leaves no plaintext DNS queries in host resolver logs.
package dohresolver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Endpoints tried in order. Overridable in tests.
var Endpoints = []string{
	"https://1.1.1.1/dns-query",
	"https://1.0.0.1/dns-query",
}

var cacheTTL = 5 * time.Minute

type dnsJSON struct {
	Status int `json:"Status"`
	Answer []struct {
		Type int    `json:"type"`
		Data string `json:"data"`
	} `json:"Answer"`
}

type cached struct {
	addrs []string
	exp   time.Time
}

type Resolver struct {
	mu    sync.Mutex
	cache map[string]cached
	http  *http.Client
}

// New returns a resolver using an isolated HTTP client (no env proxy so
// queries cannot be redirected).
func New() *Resolver {
	tr := &http.Transport{
		Proxy:               nil,
		TLSHandshakeTimeout: 5 * time.Second,
	}
	return &Resolver{cache: map[string]cached{}, http: &http.Client{Timeout: 5 * time.Second, Transport: tr}}
}

// LookupHost returns the addresses for host, preferring the cache.
func (r *Resolver) LookupHost(ctx context.Context, host string) ([]string, error) {
	if ip := net.ParseIP(host); ip != nil {
		return []string{host}, nil
	}
	if ip := net.ParseIP(strings.Trim(host, "[]")); ip != nil {
		return []string{strings.Trim(host, "[]")}, nil
	}
	r.mu.Lock()
	if c, ok := r.cache[host]; ok && time.Now().Before(c.exp) {
		addrs := c.addrs
		r.mu.Unlock()
		return addrs, nil
	}
	r.mu.Unlock()

	var lastErr error
	for _, ep := range Endpoints {
		addrs, err := r.query(ctx, ep, host)
		if err == nil && len(addrs) > 0 {
			r.mu.Lock()
			r.cache[host] = cached{addrs: addrs, exp: time.Now().Add(cacheTTL)}
			r.mu.Unlock()
			return addrs, nil
		}
		if err != nil {
			lastErr = err
		}
	}
	if lastErr == nil {
		lastErr = errors.New("no addresses returned")
	}
	return nil, lastErr
}

func (r *Resolver) query(ctx context.Context, endpoint, host string) ([]string, error) {
	u := endpoint + "?name=" + host + "&type=A"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/dns-json")
	resp, err := r.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("doh status %d", resp.StatusCode)
	}
	var out dnsJSON
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	if out.Status != 0 {
		return nil, fmt.Errorf("dns status %d", out.Status)
	}
	var addrs []string
	for _, a := range out.Answer {
		if a.Type == 1 { // A record
			addrs = append(addrs, a.Data)
		}
	}
	return addrs, nil
}

// DialContext resolves host over DoH and dials the first usable address.
// IP literals bypass resolution. If DoH fails entirely, it falls back to the
// system resolver so the agent stays reachable on unusual networks.
func (r *Resolver) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	var addrs []string
	if ip := net.ParseIP(strings.Trim(host, "[]")); ip != nil {
		addrs = []string{strings.Trim(host, "[]")}
	} else {
		addrs, err = r.LookupHost(ctx, host)
		if err != nil {
			sys := &net.Dialer{}
			return sys.DialContext(ctx, network, format(host, port))
		}
	}
	d := &net.Dialer{}
	var lastErr error
	for _, a := range addrs {
		conn, derr := d.DialContext(ctx, network, format(a, port))
		if derr == nil {
			return conn, nil
		}
		lastErr = derr
	}
	if lastErr == nil {
		lastErr = errors.New("no addresses to dial")
	}
	return nil, lastErr
}

func format(host, port string) string {
	if strings.Contains(host, ":") {
		return "[" + strings.Trim(host, "[]") + "]:" + port
	}
	return host + ":" + port
}
