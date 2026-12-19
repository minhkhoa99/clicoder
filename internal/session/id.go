package session

import (
	"crypto/rand"
	"encoding/hex"
	"time"
)

// NewID returns a sortable unique session id: UTC time plus 6 random hex chars.
func NewID() string {
	b := make([]byte, 3)
	_, _ = rand.Read(b)
	return time.Now().UTC().Format("20060102-150405") + "-" + hex.EncodeToString(b)
}
