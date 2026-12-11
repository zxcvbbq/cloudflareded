package servicehub

import (
	"crypto/rand"
	"testing"

	"github.com/rs/zerolog"
)

func NewTestLogger() *zerolog.Logger {
	l := zerolog.Nop()
	return &l
}

func NewTestSecret(t *testing.T) *Secret {
	t.Helper()
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		t.Fatal(err)
	}
	verifier, err := deriveVerifier("testpw", salt)
	if err != nil {
		t.Fatal(err)
	}
	return &Secret{
		Verifier:    verifier,
		Salt:        salt,
		BasePath:    "testbase123",
		TokenHeader: "X-Session-Id",
	}
}
