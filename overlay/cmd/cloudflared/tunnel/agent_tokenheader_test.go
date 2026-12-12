package tunnel

import (
	"sort"
	"testing"

	"github.com/urfave/cli/v2"
)

func flagNames(t *testing.T, fs []cli.Flag) []string {
	t.Helper()
	var names []string
	for _, f := range fs {
		sf, ok := f.(*cli.StringFlag)
		if !ok {
			t.Fatalf("unexpected flag type %T", f)
		}
		names = append(names, sf.Name)
	}
	sort.Strings(names)
	return names
}

func assertFlags(t *testing.T, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("flags = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("flags = %v, want %v", got, want)
		}
	}
}

// The agent exposes four switches and nothing else.
func TestAgentFlagSurface(t *testing.T) {
	assertFlags(t, flagNames(t, AgentFlags()), []string{"password", "protocol", "quick-service", "token-header"})
	for _, f := range AgentFlags() {
		sf := f.(*cli.StringFlag)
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
}

// A bare invocation is served by the global flags, which must expose the same
// four switches: the upstream --protocol is dropped and re-declared, and the
// endpoint is added under its own name.
func TestRootAgentFlags(t *testing.T) {
	assertFlags(t, flagNames(t, RootAgentFlags()), []string{"endpoint", "password", "protocol", "token-header"})

	inherited := HideInheritedFlags(tunnelFlags(false))
	for _, f := range inherited {
		for _, n := range f.Names() {
			if n == "protocol" {
				t.Fatal("inherited --protocol survived: would be a duplicate at the top level")
			}
		}
	}
	if len(inherited) == 0 {
		t.Fatal("no inherited flags left")
	}
}
