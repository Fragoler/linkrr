package library

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/fragoler/linkrr/internal/domain"
)

// srcRef is one downloadable source file with its stat result.
type srcRef struct {
	path string              // source video file
	info os.FileInfo         // stat of the source file
	item *domain.ScannedItem // owning scanned item
	ep   domain.EpisodeRef   // parsed coordinates, when series
}

// linkGroup accumulates every hardlink that shares one top-level library
// folder.
type linkGroup struct {
	dir       string // top-level library folder holding the links
	category  string
	srcs      []srcRef          // matched sources, append order
	files     map[string]string // source -> link
	seasonDir bool              // some link lives inside a "Season NN" folder
	mod       time.Time         // newest link mtime
}

// discoverRecords reconstructs link records straight from the disk: any
// library file that shares an inode with a scanned download file is a
// hardlink, even when links.json has no record of it. Matches are
// grouped by their top-level library folder, which also supplies the
// record metadata (title, year, quality, episode coordinates).
func (s *Service) discoverRecords(items []domain.ScannedItem, mappings []domain.CategoryMapping) []domain.LinkRecord {
	byCategory := map[string][]srcRef{}
	for i := range items {
		it := &items[i]
		for _, f := range it.Files {
			info, err := os.Stat(f.File)
			if err != nil {
				continue
			}
			byCategory[it.Category] = append(byCategory[it.Category],
				srcRef{path: f.File, info: info, item: it, ep: f})
		}
	}

	groups := map[string]*linkGroup{}
	var order []string

	for _, m := range mappings {
		srcs := byCategory[m.Category]
		if len(srcs) == 0 || m.Target == "" {
			continue
		}
		_ = filepath.WalkDir(m.Target, func(path string, d fs.DirEntry, err error) error {
			if err != nil || !d.Type().IsRegular() {
				return nil
			}
			info, err := d.Info()
			if err != nil {
				return nil
			}
			for _, sr := range srcs {
				if !os.SameFile(sr.info, info) {
					continue
				}
				dir := libraryGroupDir(m.Target, path)
				key := m.Category + "\x00" + dir
				g := groups[key]
				if g == nil {
					g = &linkGroup{dir: dir, category: m.Category, files: map[string]string{}}
					groups[key] = g
					order = append(order, key)
				}
				g.srcs = append(g.srcs, sr)
				g.files[sr.path] = path
				if mt := info.ModTime(); mt.After(g.mod) {
					g.mod = mt
				}
				if insideSeasonDir(m.Target, path) {
					g.seasonDir = true
				}
				break
			}
			return nil
		})
	}

	out := make([]domain.LinkRecord, 0, len(order))
	for _, key := range order {
		g := groups[key]
		var mappingKind domain.Kind
		for _, m := range mappings {
			if m.Category == g.category {
				mappingKind = m.Kind
				break
			}
		}
		out = append(out, s.buildDiskRecord(g, mappingKind))
	}
	return out
}

// buildDiskRecord turns one on-disk link group into a LinkRecord.
func (s *Service) buildDiskRecord(g *linkGroup, mappingKind domain.Kind) domain.LinkRecord {
	// Deterministic identity: the first (sorted) source path anchors the
	// item key, so IDs stay stable across rescans and match the IDs a
	// future linkrr-created record would use.
	srcs := make([]string, 0, len(g.srcs))
	for _, sr := range g.srcs {
		srcs = append(srcs, sr.path)
	}
	sort.Strings(srcs)
	anchor := g.srcs[0]
	for _, sr := range g.srcs {
		if sr.path == srcs[0] {
			anchor = sr
			break
		}
	}

	kind := mappingKind
	if !kind.Valid() {
		kind = domain.KindMovie
	}
	if g.seasonDir || anchor.item.Meta.Kind == domain.KindSeries {
		kind = domain.KindSeries
	}

	// Metadata: the library folder names the title; a link file name
	// fills in whatever the folder does not carry (year, quality).
	titleSource := filepath.Base(g.dir)
	dsts := make([]string, 0, len(g.files))
	for _, dst := range g.files {
		dsts = append(dsts, dst)
	}
	sort.Strings(dsts)
	if anchor.item.SourceDir == g.dir {
		// Links sit directly in the library root: the release is named by
		// its file, not by the category folder.
		titleSource = stripFileExt(filepath.Base(dsts[0]))
	}
	meta := s.parser.Parse(titleSource)
	fileMeta := s.parser.Parse(stripFileExt(filepath.Base(dsts[0])))
	if meta.Year == 0 {
		meta.Year = fileMeta.Year
	}
	if meta.Quality == "" {
		meta.Quality = fileMeta.Quality
	}
	meta.Kind = kind
	var eps []domain.EpisodeRef
	if kind == domain.KindSeries {
		if meta.Season <= 0 {
			meta.Season = 1
		}
		eps = s.groupEpisodes(g)
	}

	return domain.LinkRecord{
		ItemKey:   anchor.item.Key(),
		ID:        domain.NewID(anchor.item.Key()),
		SourceDir: anchor.item.SourceDir,
		TargetDir: g.dir,
		Kind:      kind,
		Files:     g.files,
		Episodes:  eps,
		Meta:      meta,
		CreatedAt: g.mod,
	}
}

// groupEpisodes recovers episode coordinates for a series group: source
// file parsing wins, the library file name is the fallback.
func (s *Service) groupEpisodes(g *linkGroup) []domain.EpisodeRef {
	var eps []domain.EpisodeRef
	for _, sr := range g.srcs {
		dst := g.files[sr.path]
		ep := sr.ep
		ep.File = sr.path
		if ep.Episode <= 0 {
			parsed := s.parser.ParseFile(stripFileExt(filepath.Base(dst)), 0, 0)
			if parsed.Episode <= 0 {
				continue // no coordinates anywhere; leave it unnumbered
			}
			ep.Season, ep.Episode, ep.EndEpisode = parsed.Season, parsed.Episode, parsed.EndEpisode
		}
		if ep.Season <= 0 {
			ep.Season = 1
		}
		eps = append(eps, ep)
	}
	sort.SliceStable(eps, func(a, b int) bool {
		if eps[a].Season != eps[b].Season {
			return eps[a].Season < eps[b].Season
		}
		if eps[a].Episode != eps[b].Episode {
			return eps[a].Episode < eps[b].Episode
		}
		return eps[a].File < eps[b].File
	})
	return eps
}

// libraryGroupDir returns the top-level folder of path under the library
// root; a file sitting directly in the root groups under the root.
func libraryGroupDir(root, path string) string {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return filepath.Dir(path)
	}
	rel = filepath.ToSlash(rel)
	if i := strings.IndexByte(rel, '/'); i > 0 {
		return filepath.Join(root, filepath.FromSlash(rel[:i]))
	}
	return root
}

// insideSeasonDir reports whether path sits inside a "Season NN" folder.
func insideSeasonDir(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	for _, seg := range strings.Split(filepath.ToSlash(rel), "/") {
		if strings.HasPrefix(strings.ToLower(seg), "season") {
			return true
		}
	}
	return false
}

func stripFileExt(name string) string {
	return strings.TrimSuffix(name, filepath.Ext(name))
}
