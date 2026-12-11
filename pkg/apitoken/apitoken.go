// Package apitoken creates and hashes opaque API tokens.
package apitoken

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
)

const tokenPrefix = "frm_"

// Generate creates a new token and its storage representation.
func Generate() (plain, hash, prefix string, err error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", "", "", fmt.Errorf("generate token: %w", err)
	}

	plain = tokenPrefix + base64.RawURLEncoding.EncodeToString(raw)
	hash = Hash(plain)
	prefix = plain[:12]
	return plain, hash, prefix, nil
}

// Hash returns the SHA-256 hex digest used for token lookup.
func Hash(plain string) string {
	sum := sha256.Sum256([]byte(plain))
	return hex.EncodeToString(sum[:])
}
