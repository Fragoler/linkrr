// Package scanner discovers downloadable items inside configured
// qBittorrent category directories and classifies them as movies or
// series, attaching parsed episode coordinates to every video file.
package scanner

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/fragoler/linkrr/internal/domain"
	"github.com/fragoler/linkrr/internal/parser"
)

// videoExtensions are the containers linkrr treats as playable video.
var videoExtensions = map[string]bool{
	".mkv": true, ".mp4": true, ".avi": true, ".mov": true,
	".wmv": true, ".flv": true, ".m4v": true, ".mpg": true,
	".mpeg": true, ".ts": true, ".m2ts": true, ".mts": true,
	".vob": true, ".webm": true, ".iso": true,
}

// Scanner walks the mapped qBittorrent category directories.
type Scanner interface {
	// Scan returns one item per discovered release. Errors are reported
	// per mapping and joined so one unreadable directory never hides the
	// rest of the collection.
	Scan(ctx context.Context, mappings []domain.CategoryMapping) ([]domain.ScannedItem, error)
}

type fsScanner struct {
	parser parser.Parser
}

// New returns the filesystem-backed scanner using the given parser.
func New(p parser.Parser) Scanner { return &fsScanner{parser: p} }

// Scan implements Scanner.
func (s *fsScanner) Scan(ctx context.Context, mappings []domain.CategoryMapping) ([]domain.ScannedItem, error) {
	var (
		items []domain.ScannedItem
		errs  []error
	)
	for _, m := range mappings {
		if err := ctx.Err(); err != nil {
			return items, err
		}
		entries, err := os.ReadDir(m.Source)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		for _, entry := range entries {
			if err := ctx.Err(); err != nil {
				return items, err
			}
			path := filepath.Join(m.Source, entry.Name())
			if entry.IsDir() {
				items = append(items, s.scanDir(path, m))
				continue
			}
			if !isVideoName(entry.Name()) {
				continue
			}
			// A loose video file directly inside the category root is
			// its own release, named after the file itself — never
			// after the category folder.
			items = append(items, s.scanLooseFile(path, m))
		}
	}
	sort.Slice(items, func(a, b int) bool {
		if items[a].Meta.Title != items[b].Meta.Title {
			return items[a].Meta.Title < items[b].Meta.Title
		}
		return items[a].SourceDir < items[b].SourceDir
	})
	return items, errors.Join(errs...)
}

// scanLooseFile builds a single-file item for a video lying directly in
// the category root. Metadata comes from the file name; the category
// folder name is never treated as a title.
func (s *fsScanner) scanLooseFile(path string, m domain.CategoryMapping) domain.ScannedItem {
	name := filepath.Base(path)
	meta := s.parser.Parse(stripExt(name))
	item := domain.ScannedItem{
		SourceDir: m.Source,
		Category:  m.Category,
		Meta:      meta,
	}
	if meta.Kind == domain.KindSeries {
		ref := s.parser.ParseFile(name, max(meta.Season, 1), 1)
		ref.File = path
		item.Files = []domain.EpisodeRef{ref}
	} else {
		item.Files = []domain.EpisodeRef{{File: path}}
	}
	return item
}

// scanDir collects every video file below dir and classifies the group.
func (s *fsScanner) scanDir(dir string, m domain.CategoryMapping) domain.ScannedItem {
	files := s.videoFiles(dir)
	meta := s.parser.Parse(filepath.Base(dir))
	item := domain.ScannedItem{SourceDir: dir, Category: m.Category, Meta: meta}

	// More than one video file strongly suggests episodic content.
	if meta.Kind != domain.KindSeries && len(files) > 1 {
		meta.Kind = domain.KindSeries
	}
	// A single video may still be an episode whose episode marker only
	// appears in the file name.
	if len(files) == 1 && meta.Kind == domain.KindMovie {
		fmeta := s.parser.Parse(stripExt(filepath.Base(files[0])))
		if fmeta.Kind == domain.KindSeries {
			meta.Kind = domain.KindSeries
		}
		if meta.Title == "" {
			meta.Title = fmeta.Title
		}
		if meta.Quality == "" {
			meta.Quality = fmeta.Quality
		}
		if meta.Source == "" {
			meta.Source = fmeta.Source
		}
	}
	item.Meta = meta

	if meta.Kind == domain.KindSeries {
		fallbackSeason := meta.Season
		if fallbackSeason <= 0 {
			fallbackSeason = 1
		}
		for i, f := range files {
			ref := s.parser.ParseFile(filepath.Base(f), fallbackSeason, i+1)
			ref.File = f
			if ref.Season <= 0 {
				ref.Season = fallbackSeason
			}
			item.Files = append(item.Files, ref)
		}
		item.SortFiles()
		if meta.Season <= 0 && len(item.Files) > 0 {
			meta.Season = item.Files[0].Season
			item.Meta = meta
		}
	} else {
		for _, f := range files {
			item.Files = append(item.Files, domain.EpisodeRef{File: f})
		}
	}
	return item
}

// videoFiles walks dir recursively and returns sorted video paths,
// skipping samples, trailers and qBittorrent partial downloads.
func (s *fsScanner) videoFiles(dir string) []string {
	var files []string
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil // skip unreadable entries silently
		}
		name := d.Name()
		lower := strings.ToLower(name)
		if !isVideoName(name) {
			return nil
		}
		if strings.Contains(lower, "sample") || strings.Contains(lower, "trailer") ||
			filepath.Ext(lower) == ".!qb" {
			return nil
		}
		files = append(files, path)
		return nil
	})
	sort.Strings(files)
	return files
}

// isVideoName reports whether name has a known video extension.
func isVideoName(name string) bool {
	return videoExtensions[strings.ToLower(filepath.Ext(name))]
}

// stripExt removes the file extension from a name.
func stripExt(name string) string {
	return strings.TrimSuffix(name, filepath.Ext(name))
}
