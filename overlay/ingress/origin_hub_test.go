package ingress

import (
	"io"
	"net/http"
	"testing"

	"github.com/cloudflare/cloudflared/servicehub"
	"github.com/rs/zerolog"
)

func testHub(t *testing.T) *servicehub.Hub {
	t.Helper()
	h := servicehub.NewForTest(t)
	return h
}

func TestHubServiceImplementsOriginService(t *testing.T) {
	var _ OriginService = &HubService{}
}

func TestHubServiceStartServesHub(t *testing.T) {
	hub := testHub(t)
	svc := &HubService{Hub: hub}
	log := zerolog.Nop()
	shutdown := make(chan struct{})
	if err := svc.start(&log, shutdown, OriginRequestConfig{}); err != nil {
		t.Fatalf("start: %v", err)
	}
	resp, err := http.Get(svc.url.String() + "/testbase123/")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Errorf("status = %d, want 200 (login page)", resp.StatusCode)
	}
	body, _ := io.ReadAll(resp.Body)
	if len(body) == 0 {
		t.Error("empty login page")
	}
	close(shutdown)
}
