// Package domain contains the core entities of linkrr. The types here are
// intentionally free of I/O and UI concerns, so the parser, scanner, store
// and TUI layers can all depend on them without coupling to each other.
package domain

import "strings"

// Kind classifies content by the naming scheme Jellyfin expects for it.
type Kind string

const (
	// KindMovie is a standalone film. Naming convention:
	// "Title (Year)/Title (Year) [Quality].ext".
	KindMovie Kind = "movie"
	// KindSeries is any episodic content, including anime. Naming
	// convention: "Title (Year)/Season 01/Title (Year) - S01E01.ext".
	KindSeries Kind = "series"
)

// Label returns a human readable name for the kind.
func (k Kind) Label() string {
	switch k {
	case KindMovie:
		return "Movie"
	case KindSeries:
		return "Series"
	default:
		return string(k)
	}
}

// Valid reports whether k is one of the known kinds.
func (k Kind) Valid() bool { return k == KindMovie || k == KindSeries }

// Meta is the editable metadata that drives Jellyfin-friendly naming.
// It is parsed from release names first, then may be corrected by the user
// in the TUI before anything is linked.
type Meta struct {
	Title   string // display title, e.g. "Dune: Part Two"
	Year    int    // release year; 0 when unknown
	Quality string // resolution tier, e.g. "2160p", "1080p"; "" when unknown
	Source  string // release source, e.g. "BluRay", "WEB-DL"; "" when unknown
	Codec   string // video codec, e.g. "x264", "x265"; "" when unknown
	Edition string // edition tag, e.g. "Extended", "Remastered"; "" when absent
	Group   string // release group; never used in Jellyfin names
	Kind    Kind   // movie or series
	Season  int    // series: season number, 0 means unknown
}

// SameTitle reports whether both metas describe the same title and year.
func (m Meta) SameTitle(other Meta) bool {
	return strings.EqualFold(m.Title, other.Title) && m.Year == other.Year
}
