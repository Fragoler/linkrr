package domain

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

// EpisodeRef binds one video file to its position inside a series.
type EpisodeRef struct {
	File       string // absolute path of the source video file
	Season     int    // 0 when unknown
	Episode    int    // first episode covered by the file
	EndEpisode int    // last episode; greater than Episode for multi-episode files
}

// Label renders the "S01E02" or "S01E02-E03" style coordinates.
func (e EpisodeRef) Label() string {
	if e.EndEpisode > e.Episode {
		return fmt.Sprintf("S%02dE%02d-E%02d", e.Season, e.Episode, e.EndEpisode)
	}
	return fmt.Sprintf("S%02dE%02d", e.Season, e.Episode)
}

// ScannedItem is one download discovered inside a qBittorrent category
// directory. It groups the video files that belong together plus the
// metadata parsed from the release name.
type ScannedItem struct {
	// SourceDir is the release directory, or the category root when the
	// video files sit directly inside it.
	SourceDir string
	// Category is the qBittorrent category label the item was found in;
	// it ties the item back to its CategoryMapping.
	Category string
	// Files are the video files of this item, ordered by episode.
	Files []EpisodeRef
	Meta  Meta
}

// Display returns the title shown in the UI: the parsed title when known,
// otherwise the release directory name.
func (i ScannedItem) Display() string {
	if i.Meta.Title != "" {
		return i.Meta.Title
	}
	return filepath.Base(i.SourceDir)
}

// Key is a stable identity used to remember which scanned items have
// already been linked.
func (i ScannedItem) Key() string {
	paths := make([]string, 0, len(i.Files))
	for _, f := range i.Files {
		paths = append(paths, f.File)
	}
	sort.Strings(paths)
	return i.SourceDir + "\x00" + strings.Join(paths, "\x00")
}

// SortFiles orders the file list by episode coordinates, falling back to
// the file path so the result is deterministic.
func (i *ScannedItem) SortFiles() {
	sort.SliceStable(i.Files, func(a, b int) bool {
		x, y := i.Files[a], i.Files[b]
		if x.Season != y.Season {
			return x.Season < y.Season
		}
		if x.Episode != y.Episode {
			return x.Episode < y.Episode
		}
		return x.File < y.File
	})
}
