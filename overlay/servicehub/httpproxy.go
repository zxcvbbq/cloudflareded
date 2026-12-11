package servicehub

import (
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
)

// serveHTTPProxy forwards requests for an HTTP connection to its origin,
// rewriting absolute Location headers back to relative so the tunnel stays
// transparent.
func (h *Hub) serveHTTPProxy(w http.ResponseWriter, r *http.Request, svcID string) {
	svc, ok := h.lookupHTTP(svcID)
	if !ok {
		h.writeJSON(w, http.StatusNotFound, map[string]string{"error": "no such connection"})
		return
	}
	if !h.bridgeAuth(r, svcID) {
		h.writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}

	target, err := url.Parse(svc.TargetURL)
	if err != nil {
		h.writeJSON(w, http.StatusBadGateway, map[string]string{"error": "bad target"})
		return
	}
	if target.Path != "" && target.Path != "/" {
		// Origins with a base path: join the remaining request path.
		r.URL.Path = strings.TrimSuffix(target.Path, "/") + r.URL.Path
	}
	r.Host = target.Host
	if svc.HostHeader != "" {
		r.Host = svc.HostHeader
	}
	r.URL.Scheme = target.Scheme
	r.URL.Host = target.Host

	proxy := &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(target)
			pr.Out.URL.Path = r.URL.Path
			pr.Out.URL.RawPath = r.URL.RawPath
			pr.Out.Host = r.Host
			pr.Out.Header.Set("Accept-Encoding", "")
			stripHopByHop(pr.Out.Header)
		},
		ModifyResponse: func(resp *http.Response) error {
			if loc := resp.Header.Get("Location"); loc != "" {
				resp.Header.Set("Location", rewriteLocation(loc, target))
			}
			return nil
		},
	}
	proxy.ServeHTTP(w, r)
}

var hopByHopHeaders = []string{
	"Connection", "Proxy-Connection", "Keep-Alive", "Proxy-Authenticate",
	"Proxy-Authorization", "Te", "Trailer", "Transfer-Encoding", "Upgrade",
}

func stripHopByHop(h http.Header) {
	for _, name := range hopByHopHeaders {
		h.Del(name)
	}
}

// rewriteLocation turns an absolute Location pointing at the origin into a
// path-only URL; anything else passes through untouched.
func rewriteLocation(loc string, target *url.URL) string {
	u, err := url.Parse(loc)
	if err != nil {
		return loc
	}
	if u.Host == "" {
		return loc // already relative
	}
	if u.Host == target.Host {
		u.Host = ""
		u.Scheme = ""
		return u.String()
	}
	return loc
}
