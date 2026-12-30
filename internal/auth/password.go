package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

// Argon2id settings for the one admin password.
const (
	argonTime    = 3
	argonMemory  = 64 * 1024 // KiB
	argonThreads = 2
	argonKey     = 32
	MinPassword  = 12
)

var b64 = base64.RawStdEncoding

// HashPassword returns the usual $argon2id$... string.
func HashPassword(password string) string {
	salt := make([]byte, 16)
	rand.Read(salt)
	key := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKey)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, argonMemory, argonTime, argonThreads, b64.EncodeToString(salt), b64.EncodeToString(key))
}

var errHash = errors.New("ADMIN_PASSWORD_HASH is not an Argon2id hash; run go run ./tools/admin-password")

type argonHash struct {
	memory, time uint32
	threads      uint8
	salt, key    []byte
}

func parseHash(s string) (h argonHash, err error) {
	parts := strings.Split(s, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return h, errHash
	}
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &h.memory, &h.time, &h.threads); err != nil {
		return h, errHash
	}
	h.salt, err = b64.DecodeString(parts[4])
	if err == nil {
		h.key, err = b64.DecodeString(parts[5])
	}
	if err != nil || h.time == 0 || h.threads == 0 || h.memory > 1<<20 || len(h.key) < 16 {
		return h, errHash
	}
	return h, nil
}

// ValidHash reports whether the configured hash can be used at all.
func ValidHash(s string) error {
	_, err := parseHash(s)
	return err
}

func CheckPassword(hash, password string) bool {
	h, err := parseHash(hash)
	if err != nil {
		return false
	}
	key := argon2.IDKey([]byte(password), h.salt, h.time, h.memory, h.threads, uint32(len(h.key)))
	return subtle.ConstantTimeCompare(key, h.key) == 1
}
