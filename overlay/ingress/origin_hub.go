package ingress

import (
	"net"
	"net/http"
	"net/url"
	"strconv"

	"github.com/rs/zerolog"
)

// HubService is a managed origin that serves the embedded hub on a random
// loopback listener. It embeds httpService so the standard HTTP/websocket
// origin machinery proxies to it unchanged.
type HubService struct {
	// Hub is the hub HTTP handler (servicehub.Hub implements http.Handler).
	Hub http.Handler

	httpService
}

func (o *HubService) String() string {
	if o.url == nil {
		return "hub"
	}
	return "hub:" + o.url.String()
}

func (o HubService) MarshalJSON() ([]byte, error) {
	return o.httpService.MarshalJSON()
}

func (o *HubService) start(log *zerolog.Logger, shutdownC <-chan struct{}, cfg OriginRequestConfig) error {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	if portSetter, ok := o.Hub.(interface{ SetForbiddenPort(int) }); ok {
		_, port, _ := net.SplitHostPort(l.Addr().String())
		if p, cerr := strconv.Atoi(port); cerr == nil {
			portSetter.SetForbiddenPort(p)
		}
	}
	srv := &http.Server{Handler: o.Hub}
	go srv.Serve(l) //nolint:errcheck
	go func() {
		<-shutdownC
		srv.Close()
	}()
	o.url = &url.URL{Scheme: "http", Host: l.Addr().String()}
	return o.httpService.start(log, shutdownC, cfg)
}
