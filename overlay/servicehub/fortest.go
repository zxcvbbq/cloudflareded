package servicehub

import (
	"crypto/rand"
	"testing"

	"github.com/rs/zerolog"
)

// NewForTest builds a hub with random credentials for cross-package tests.
// Test-only helper: references testing to discourage production use.
func NewForTest(t *testing.T) *Hub {
	salt := make([]byte, saltLen)
	rand.Read(salt)
	verifier, _ := deriveVerifier("testpw", salt)
	sec := &Secret{Verifier: verifier, Salt: salt, BasePath: "testbase123", TokenHeader: "X-Session-Id"}
	log := zerolog.Nop()
	return New(Config{BasePath: sec.BasePath, TokenHeader: sec.TokenHeader, MaxBody: 1 << 20}, sec, &log)
}
