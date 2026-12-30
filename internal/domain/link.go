package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"time"
)

// LinkRecord remembers one completed linking job so the TUI can list,
// edit and undo it later.
type LinkRecord struct {
	ID        string            // stable id derived from the item key
	ItemKey   string            // identity of the originating scanned item
	SourceDir string            // qBittorrent item directory
	TargetDir string            // Jellyfin folder created for it
	Kind      Kind              // naming scheme used for the links
	Files     map[string]string // source video path -> hardlink path
	Episodes  []EpisodeRef      // series only; aligned with Files keys
	Meta      Meta              // metadata used to name the links
	CreatedAt time.Time
}

// NewID derives a stable, short record id from an item key.
func NewID(itemKey string) string {
	sum := sha256.Sum256([]byte(itemKey))
	return hex.EncodeToString(sum[:8])
}
