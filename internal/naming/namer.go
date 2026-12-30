// Package naming builds Jellyfin-friendly folder and file names from media
// metadata. The conventions follow the Jellyfin media naming docs:
// https://jellyfin.org/docs/general/server/media/movies/
// https://jellyfin.org/docs/general/server/media/shows/
package naming

import (
	"fmt"
	"strings"

	"github.com/fragoler/linkrr/internal/domain"
)

// Namer turns metadata into Jellyfin-friendly paths. Implementations must
// be pure so the UI can render live previews.
type Namer interface {
	// MovieFolder names the destination folder of a movie.
	MovieFolder(m domain.Meta) string
	// MovieFile names the i-th (0-based) of count video files of a movie.
	MovieFile(m domain.Meta, index, count int, ext string) string
	// SeriesFolder names the destination folder of a series.
	SeriesFolder(m domain.Meta) string
	// SeasonFolder names the season sub-folder.
	SeasonFolder(season int) string
	// SeriesFile names a single episode file.
	SeriesFile(m domain.Meta, ep domain.EpisodeRef, ext string) string
}

type jellyfinNamer struct{}

// NewJellyfin returns the default Jellyfin-convention namer.
func NewJellyfin() Namer { return jellyfinNamer{} }

// baseName renders "Title (Year)" with the year omitted when unknown.
func baseName(m domain.Meta) string {
	name := Sanitize(m.Title)
	if name == "" {
		name = "Unknown"
	}
	if m.Year > 0 {
		name += fmt.Sprintf(" (%d)", m.Year)
	}
	return name
}

// tag renders a single " [a b]" bracket section from the given parts.
func tag(parts ...string) string {
	kept := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = Sanitize(p); p != "" {
			kept = append(kept, p)
		}
	}
	if len(kept) == 0 {
		return ""
	}
	return " [" + strings.Join(kept, " ") + "]"
}

func (jellyfinNamer) MovieFolder(m domain.Meta) string {
	return baseName(m)
}

func (jellyfinNamer) MovieFile(m domain.Meta, index, count int, ext string) string {
	name := baseName(m) + tag(m.Quality, m.Edition)
	if count > 1 {
		name += fmt.Sprintf(" - part%d", index+1)
	}
	return name + normalizeExt(ext)
}

func (jellyfinNamer) SeriesFolder(m domain.Meta) string {
	return baseName(m)
}

func (jellyfinNamer) SeasonFolder(season int) string {
	if season <= 0 {
		season = 1
	}
	return fmt.Sprintf("Season %02d", season)
}

func (jellyfinNamer) SeriesFile(m domain.Meta, ep domain.EpisodeRef, ext string) string {
	name := baseName(m) + " - " + ep.Label() + tag(m.Quality, m.Edition)
	return name + normalizeExt(ext)
}

// normalizeExt guarantees a lower-case, dot-prefixed extension.
func normalizeExt(ext string) string {
	ext = strings.ToLower(strings.TrimSpace(ext))
	if ext == "" {
		return ""
	}
	if !strings.HasPrefix(ext, ".") {
		ext = "." + ext
	}
	return ext
}
