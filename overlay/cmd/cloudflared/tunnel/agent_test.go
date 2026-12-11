package tunnel

import (
	"testing"

	"github.com/cloudflare/cloudflared/ingress"
	"github.com/cloudflare/cloudflared/servicehub"
)

func TestAgentBuildsHubIngress(t *testing.T) {
	hub := servicehub.NewForTest(t)
	ing := hubIngress(hub)
	if len(ing.Rules) != 1 {
		t.Fatalf("rules = %d, want 1", len(ing.Rules))
	}
	if _, ok := ing.Rules[0].Service.(*ingress.HubService); !ok {
		t.Fatalf("service type = %T, want *ingress.HubService", ing.Rules[0].Service)
	}
	if ing.CatchAll() == nil {
		t.Fatal("no catch-all rule")
	}
}
