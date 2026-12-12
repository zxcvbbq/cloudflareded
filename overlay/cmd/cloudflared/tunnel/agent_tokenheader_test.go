package tunnel

import (
	"sort"
	"testing"

	"github.com/urfave/cli/v2"
)

// The agent exposes four switches and nothing else.
func TestAgentFlagSurface(t *testing.T) {
	var names []string
	for _, f := range AgentFlags() {
		sf, ok := f.(*cli.StringFlag)
		if !ok {
			t.Fatalf("unexpected flag type %T", f)
		}
		names = append(names, sf.Name)
		switch sf.Name {
		case "quick-service":
			if sf.Value != defaultQuickService {
				t.Errorf("endpoint default = %q", sf.Value)
			}
			if len(sf.Aliases) == 0 || sf.Aliases[0] != "endpoint" {
				t.Errorf("endpoint alias missing: %v", sf.Aliases)
			}
		case "protocol":
			if sf.Value != protocolAuto {
				t.Errorf("protocol default = %q, want auto", sf.Value)
			}
		case "token-header":
			if sf.Value != "X-Session-Id" {
				t.Errorf("token-header default = %q", sf.Value)
			}
		}
	}
	sort.Strings(names)
	want := []string{"password", "protocol", "quick-service", "token-header"}
	if len(names) != len(want) {
		t.Fatalf("flags = %v, want %v", names, want)
	}
	for i := range want {
		if names[i] != want[i] {
			t.Fatalf("flags = %v, want %v", names, want)
		}
	}
}

// A bare invocation goes through the global flag set, which already carries the
// endpoint and protocol flags: only the new ones are added there.
func TestRootAgentFlagsNoDuplicates(t *testing.T) {
	for _, f := range RootAgentFlags() {
		sf := f.(*cli.StringFlag)
		if sf.Name == "quick-service" || sf.Name == "protocol" {
			t.Errorf("%s is already a global flag", sf.Name)
		}
	}
}
