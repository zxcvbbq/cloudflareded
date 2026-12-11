package servicehub

import "crypto/subtle"

// BuildPassword is injected at build time:
//
//	-ldflags "-X github.com/cloudflare/cloudflared/servicehub.BuildPassword=<pw>"
//
// When set, it is the only accepted panel password; the secret file then
// carries only the panel path.
var BuildPassword string

// checkPassword validates a login attempt. A build-time password, when
// present, takes precedence over the secret-file verifier.
func (h *Hub) checkPassword(password string) bool {
	if BuildPassword != "" {
		return subtle.ConstantTimeCompare([]byte(password), []byte(BuildPassword)) == 1
	}
	return h.secret.verify(password)
}
