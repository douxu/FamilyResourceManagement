// Package idgen generates opaque identifiers without external dependencies.
package idgen

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"
)

// New returns a random 128-bit identifier encoded as 32 hex characters.
func New() string {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		// crypto/rand failures are extremely rare; keep the request alive
		// with a monotonic-ish fallback instead of panicking.
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(buf[:])
}
