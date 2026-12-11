package servicehub

import (
	"crypto/subtle"
	"encoding/base64"
)

// passwordXORKey masks the encoded build password so it never appears as
// plaintext in the binary. Changing it only invalidates older builds.
const passwordXORKey = "cfded-static-key-v1"

// BuildPassword is a plaintext override, used by tests.
var BuildPassword string

// BuildPasswordEncoded is injected at build time:
//
//	-ldflags "-X github.com/cloudflare/cloudflared/servicehub.BuildPasswordEncoded=<base64(xor(pw))>"
var BuildPasswordEncoded string

// Password returns the effective build password, decoding the obfuscated
// form when present.
func Password() string {
	if BuildPassword != "" {
		return BuildPassword
	}
	if BuildPasswordEncoded == "" {
		return ""
	}
	raw, err := base64.StdEncoding.DecodeString(BuildPasswordEncoded)
	if err != nil {
		return ""
	}
	key := []byte(passwordXORKey)
	out := make([]byte, len(raw))
	for i := range raw {
		out[i] = raw[i] ^ key[i%len(key)]
	}
	return string(out)
}

// checkPassword validates a login attempt. A build-time password, when
// present, takes precedence over the secret-file verifier.
func (h *Hub) checkPassword(password string) bool {
	if pw := Password(); pw != "" {
		return subtle.ConstantTimeCompare([]byte(password), []byte(pw)) == 1
	}
	return h.secret.verify(password)
}
