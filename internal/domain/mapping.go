package domain

import "fmt"

// CategoryMapping wires one qBittorrent category directory to the Jellyfin
// library directory that should receive hardlinks from it.
type CategoryMapping struct {
	Category string // qBittorrent category label, e.g. "movies"
	Source   string // qBittorrent download root for this category
	Target   string // Jellyfin library root for this category
	Kind     Kind   // naming scheme applied to items from this category
}

// Validate returns an error when the mapping cannot be used.
func (m CategoryMapping) Validate() error {
	switch {
	case m.Category == "":
		return fmt.Errorf("category name is empty")
	case m.Source == "":
		return fmt.Errorf("source directory is empty")
	case m.Target == "":
		return fmt.Errorf("target directory is empty")
	case !m.Kind.Valid():
		return fmt.Errorf("unknown content kind %q", m.Kind)
	}
	return nil
}
