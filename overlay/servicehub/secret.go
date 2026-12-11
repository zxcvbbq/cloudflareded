package servicehub

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/crypto/scrypt"
)

// Secret holds the password verifier and panel parameters persisted in the
// operator-provided secret file. The plaintext password never persists.
type Secret struct {
	Verifier    []byte
	Salt        []byte
	BasePath    string
	TokenHeader string
}

const (
	scryptN = 32768
	scryptR = 8
	scryptP = 1
	keyLen  = 32
	saltLen = 16
)

const magic = "CFDED1!#"

func deriveVerifier(password string, salt []byte) ([]byte, error) {
	return scrypt.Key([]byte(password), salt, scryptN, scryptR, scryptP, keyLen)
}

func (s *Secret) verify(password string) bool {
	if len(s.Verifier) != keyLen || len(s.Salt) != saltLen {
		return false
	}
	cand, err := deriveVerifier(password, s.Salt)
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(cand, s.Verifier) == 1
}

func randomBasePath() (string, error) {
	const alphabet = "abcdefghijklmnopqrstuvwxyz0123456789"
	buf := make([]byte, 12)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	out := make([]byte, 12)
	for i, b := range buf {
		out[i] = alphabet[int(b)%len(alphabet)]
	}
	return string(out), nil
}

// LoadOrCreateSecret creates the secret file (0600) with a scrypt verifier if
// missing, or verifies the password against the existing one. A wrong password
// never overwrites the file.
func LoadOrCreateSecret(path, password, basePath string) (*Secret, error) {
	if path == "" {
		return nil, errors.New("secret file path is required")
	}
	if data, err := os.ReadFile(path); err == nil {
		sec, perr := parseSecretFile(data)
		if perr != nil {
			return nil, fmt.Errorf("secret file %s is corrupt: %w", path, perr)
		}
		if !sec.verify(password) {
			return nil, errors.New("password does not match secret file")
		}
		return sec, nil
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("read secret file: %w", err)
	}

	if password == "" {
		return nil, errors.New("no secret file and no password provided")
	}
	if basePath == "" {
		var err error
		basePath, err = randomBasePath()
		if err != nil {
			return nil, err
		}
	}
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	verifier, err := deriveVerifier(password, salt)
	if err != nil {
		return nil, err
	}
	sec := &Secret{Verifier: verifier, Salt: salt, BasePath: basePath}
	if err := writeSecretFile(path, sec); err != nil {
		return nil, err
	}
	return sec, nil
}

// File format: magic(8) || u16 basePathLen || basePath || u16 headerLen ||
// header || salt(16) || verifier(32). No plaintext secrets.
func parseSecretFile(data []byte) (*Secret, error) {
	if len(data) < 8+2 || string(data[:8]) != magic {
		return nil, errors.New("bad magic")
	}
	off := 8
	readStr := func() (string, error) {
		if off+2 > len(data) {
			return "", errors.New("truncated")
		}
		n := int(binary.LittleEndian.Uint16(data[off : off+2]))
		off += 2
		if off+n > len(data) {
			return "", errors.New("truncated")
		}
		s := string(data[off : off+n])
		off += n
		return s, nil
	}
	sec := &Secret{}
	var err error
	if sec.BasePath, err = readStr(); err != nil {
		return nil, err
	}
	if sec.TokenHeader, err = readStr(); err != nil {
		return nil, err
	}
	rest := len(data) - off
	if rest != saltLen+keyLen {
		return nil, fmt.Errorf("bad key material length %d", rest)
	}
	sec.Salt = append([]byte(nil), data[off:off+saltLen]...)
	sec.Verifier = append([]byte(nil), data[off+saltLen:]...)
	return sec, nil
}

func writeSecretFile(path string, sec *Secret) error {
	buf := make([]byte, 0, len(magic)+2+len(sec.BasePath)+2+len(sec.TokenHeader)+saltLen+keyLen)
	buf = append(buf, magic...)
	buf = binary.LittleEndian.AppendUint16(buf, uint16(len(sec.BasePath)))
	buf = append(buf, sec.BasePath...)
	hdr := sec.TokenHeader
	if hdr == "" {
		hdr = "X-Session-Id"
	}
	sec.TokenHeader = hdr
	buf = binary.LittleEndian.AppendUint16(buf, uint16(len(hdr)))
	buf = append(buf, hdr...)
	buf = append(buf, sec.Salt...)
	buf = append(buf, sec.Verifier...)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, buf, 0o600)
}
