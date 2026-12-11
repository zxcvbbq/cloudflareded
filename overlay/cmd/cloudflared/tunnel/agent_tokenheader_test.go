package tunnel

import (
	"testing"

	"github.com/urfave/cli/v2"
)

func TestAgentTokenHeaderFlag(t *testing.T) {
	cmd := AgentCommand()
	for _, f := range cmd.Flags {
		if sf, ok := f.(*cli.StringFlag); ok && sf.Name == "token-header" {
			if sf.Value != "X-Session-Id" {
				t.Errorf("token-header default = %q, want X-Session-Id", sf.Value)
			}
			return
		}
	}
	t.Fatal("no --token-header flag")
}

func TestAgentHubPathDefault(t *testing.T) {
	cmd := AgentCommand()
	for _, f := range cmd.Flags {
		if sf, ok := f.(*cli.StringFlag); ok && sf.Name == "hub-path" {
			if sf.Value != "secparty" {
				t.Errorf("hub-path default = %q, want secparty", sf.Value)
			}
			return
		}
	}
	t.Fatal("no --hub-path flag")
}
