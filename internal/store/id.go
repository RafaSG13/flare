package store

import (
	"crypto/sha256"
	"encoding/hex"
	"time"
)

// newID builds the identifier of a stored run: a UTC timestamp followed by
// the first 8 hex digits of the SHA-256 of its serialized content, e.g.
// "20260121T093015Z-3f2a9c1e".
//
// The timestamp comes first so that sorting IDs as strings is sorting them
// chronologically. The hash tells apart runs saved within the same second.
// The time is a parameter (instead of calling time.Now here) so the function
// is deterministic and testable.
//
// Resolution is one second: two different runs saved in the same second get
// different IDs, but their relative order is not guaranteed.
func newID(t time.Time, content []byte) string {
	sum := sha256.Sum256(content)
	return t.UTC().Format("20060102T150405Z") + "-" + hex.EncodeToString(sum[:])[:8]
}
