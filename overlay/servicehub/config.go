package servicehub

// Configuration for the embedded hub. Everything lives in memory at runtime;
// only SecretFile touches disk.
type Config struct {
	// BasePath is the URL prefix under which the hub serves, e.g. "x7k9...".
	// Empty means a random one is generated on secret creation.
	BasePath string
	// SecretFile is the path of the operator-provided secret file.
	SecretFile string
	// TokenHeader is the HTTP header carrying per-service tokens.
	TokenHeader string
	// MaxBody caps all request body reads.
	MaxBody int64
}

func (c *Config) withDefaults() Config {
	out := *c
	if out.TokenHeader == "" {
		out.TokenHeader = "X-Session-Id"
	}
	if out.MaxBody <= 0 {
		out.MaxBody = 1 << 20
	}
	return out
}
