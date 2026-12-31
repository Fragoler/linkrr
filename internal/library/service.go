package library

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/fragoler/linkrr/internal/domain"
	"github.com/fragoler/linkrr/internal/naming"
	"github.com/fragoler/linkrr/internal/parser"
	"github.com/fragoler/linkrr/internal/scanner"
)

// MappingRepo persists category mappings. Consumer-side interfaces keep
// the store implementation swappable (Dependency Inversion).
type MappingRepo interface {
	LoadMappings() ([]domain.CategoryMapping, error)
	SaveMappings([]domain.CategoryMapping) error
}

// LinkRepo persists link records.
type LinkRepo interface {
	LoadLinks() ([]domain.LinkRecord, error)
	SaveLinks([]domain.LinkRecord) error
}

// Service orchestrates scanning, linking and record maintenance. It is
// safe for concurrent use as long as callers serialize mutations (the TUI
// update loop does).
type Service struct {
	scanner  scanner.Scanner
	namer    naming.Namer
	parser   parser.Parser
	mappings MappingRepo
	links    LinkRepo
	linker   Linker
	now      func() time.Time
}

// NewService wires the service together.
func NewService(s scanner.Scanner, n naming.Namer, p parser.Parser, mappings MappingRepo, links LinkRepo, l Linker) *Service {
	return &Service{
		scanner:  s,
		namer:    n,
		parser:   p,
		mappings: mappings,
		links:    links,
		linker:   l,
		now:      time.Now,
	}
}

// Namer exposes the naming engine for UI previews.
func (s *Service) Namer() naming.Namer { return s.namer }

// Mappings returns all configured category mappings.
func (s *Service) Mappings() ([]domain.CategoryMapping, error) {
	return s.mappings.LoadMappings()
}

// SaveMappings validates and persists the mapping set.
func (s *Service) SaveMappings(mappings []domain.CategoryMapping) error {
	for i, m := range mappings {
		if err := m.Validate(); err != nil {
			return fmt.Errorf("mapping %q: %w", m.Category, err)
		}
		mappings[i] = m
	}
	return s.mappings.SaveMappings(mappings)
}

// Pending scans every category directory and returns the items that are
// not linked yet. Scan errors are non-fatal and returned alongside.
//
// An item counts as linked when either a LinkRecord exists for it or
// every one of its files already has a same-inode twin (hardlink)
// somewhere under the mapped Jellyfin library — so links created
// manually or by older runs are recognized without any records.
func (s *Service) Pending() ([]domain.ScannedItem, error) {
	mappings, err := s.mappings.LoadMappings()
	if err != nil {
		return nil, err
	}
	items, scanErr := s.scanner.Scan(context.Background(), mappings)
	links, err := s.links.LoadLinks()
	if err != nil {
		return nil, err
	}
	linked := make(map[string]bool, len(links))
	for _, l := range links {
		linked[l.ItemKey] = true
	}

	// Disk-level recognition, keyed by the category each item came from.
	targets := make(map[string]string, len(mappings))
	for _, m := range mappings {
		targets[m.Category] = m.Target
	}
	stats := map[string][]os.FileInfo{}

	pending := make([]domain.ScannedItem, 0, len(items))
	for _, item := range items {
		if linked[item.Key()] {
			continue
		}
		if tgt := targets[item.Category]; tgt != "" && s.onDiskLinked(item, tgt, stats) {
			continue
		}
		pending = append(pending, item)
	}
	return pending, scanErr
}

// onDiskLinked reports whether every video file of the item is already
// hardlinked somewhere under the target tree. Candidate stats are cached
// per target root for the duration of one scan.
func (s *Service) onDiskLinked(item domain.ScannedItem, target string, cache map[string][]os.FileInfo) bool {
	if len(item.Files) == 0 {
		return false
	}
	candidates, ok := cache[target]
	if !ok {
		candidates = collectTargetStats(target)
		cache[target] = candidates
	}
	if len(candidates) == 0 {
		return false
	}
	for _, f := range item.Files {
		if !sameFileAnywhere(f.File, candidates) {
			return false
		}
	}
	return true
}

// Records returns all link records ordered by title: the stored ones
// plus records reconstructed from hardlinks found on disk (links created
// manually or by older runs). Stored records win on ID collisions;
// editing a disk-discovered record adopts it into the store.
func (s *Service) Records() ([]domain.LinkRecord, error) {
	stored, err := s.links.LoadLinks()
	if err != nil {
		return nil, err
	}
	mappings, err := s.mappings.LoadMappings()
	if err != nil {
		return nil, err
	}
	items, _ := s.scanner.Scan(context.Background(), mappings)

	merged := make([]domain.LinkRecord, 0, len(stored))
	seen := make(map[string]bool, len(stored))
	for _, r := range stored {
		if !seen[r.ID] {
			merged = append(merged, r)
			seen[r.ID] = true
		}
	}
	for _, r := range s.discoverRecords(items, mappings) {
		if !seen[r.ID] {
			merged = append(merged, r)
			seen[r.ID] = true
		}
	}
	sort.Slice(merged, func(a, b int) bool {
		if merged[a].Meta.Title != merged[b].Meta.Title {
			return merged[a].Meta.Title < merged[b].Meta.Title
		}
		return merged[a].TargetDir < merged[b].TargetDir
	})
	return merged, nil
}

// Link creates the destination folder structure, hardlinks every video
// file under its Jellyfin name and records the job.
func (s *Service) Link(item domain.ScannedItem, mapping domain.CategoryMapping, meta domain.Meta) (*domain.LinkRecord, error) {
	if err := mapping.Validate(); err != nil {
		return nil, err
	}
	if !meta.Kind.Valid() {
		meta.Kind = mapping.Kind
	}
	if strings.TrimSpace(meta.Title) == "" {
		meta.Title = filepath.Base(item.SourceDir)
	}

	rec := &domain.LinkRecord{
		ItemKey:   item.Key(),
		SourceDir: item.SourceDir,
		Kind:      meta.Kind,
		Files:     map[string]string{},
		Meta:      meta,
		CreatedAt: s.now(),
	}

	var folder string
	switch meta.Kind {
	case domain.KindMovie:
		folder = filepath.Join(mapping.Target, s.namer.MovieFolder(meta))
		if err := s.linker.MkdirAll(folder); err != nil {
			return nil, err
		}
		files := make([]domain.EpisodeRef, len(item.Files))
		copy(files, item.Files)
		sort.Slice(files, func(a, b int) bool { return files[a].File < files[b].File })
		for i, f := range files {
			ext := strings.ToLower(filepath.Ext(f.File))
			dst := filepath.Join(folder, s.namer.MovieFile(meta, i, len(files), ext))
			if err := s.ensureLink(f.File, dst); err != nil {
				return nil, err
			}
			rec.Files[f.File] = dst
		}
	case domain.KindSeries:
		folder = filepath.Join(mapping.Target, s.namer.SeriesFolder(meta))
		if err := s.linker.MkdirAll(folder); err != nil {
			return nil, err
		}
		files := make([]domain.EpisodeRef, len(item.Files))
		copy(files, item.Files)
		sort.SliceStable(files, func(a, b int) bool {
			if files[a].Season != files[b].Season {
				return files[a].Season < files[b].Season
			}
			if files[a].Episode != files[b].Episode {
				return files[a].Episode < files[b].Episode
			}
			return files[a].File < files[b].File
		})
		for _, ep := range files {
			season := ep.Season
			if season <= 0 {
				season = meta.Season
			}
			if season <= 0 {
				season = 1
			}
			ep.Season = season
			seasonDir := filepath.Join(folder, s.namer.SeasonFolder(season))
			if err := s.linker.MkdirAll(seasonDir); err != nil {
				return nil, err
			}
			ext := strings.ToLower(filepath.Ext(ep.File))
			dst := filepath.Join(seasonDir, s.namer.SeriesFile(meta, ep, ext))
			if err := s.ensureLink(ep.File, dst); err != nil {
				return nil, err
			}
			rec.Files[ep.File] = dst
			rec.Episodes = append(rec.Episodes, ep)
		}
	default:
		return nil, fmt.Errorf("unknown content kind %q", meta.Kind)
	}

	rec.TargetDir = folder
	rec.ID = domain.NewID(item.Key())
	if err := s.replaceRecord(*rec); err != nil {
		return nil, err
	}
	return rec, nil
}

// UpdateRecord renames the destination folder and hardlinks in place
// after the user edited the metadata. Sources are never touched.
func (s *Service) UpdateRecord(rec domain.LinkRecord, meta domain.Meta) (*domain.LinkRecord, error) {
	if strings.TrimSpace(meta.Title) == "" {
		return nil, errors.New("title must not be empty")
	}
	meta.Kind = rec.Kind
	parent := filepath.Dir(rec.TargetDir)

	var newTarget string
	switch rec.Kind {
	case domain.KindMovie:
		newTarget = filepath.Join(parent, s.namer.MovieFolder(meta))
	case domain.KindSeries:
		newTarget = filepath.Join(parent, s.namer.SeriesFolder(meta))
	default:
		return nil, fmt.Errorf("unknown record kind %q", rec.Kind)
	}
	inPlace := newTarget == rec.TargetDir
	if !inPlace {
		if err := s.linker.MkdirAll(newTarget); err != nil {
			return nil, err
		}
	}

	// Remember the old season directories so they can be pruned after an
	// in-place season renumbering.
	oldSeasonDirs := map[string]bool{}
	for _, dst := range rec.Files {
		if rec.Kind == domain.KindSeries {
			oldSeasonDirs[filepath.Dir(dst)] = true
		}
	}

	newFiles := make(map[string]string, len(rec.Files))
	var newEpisodes []domain.EpisodeRef

	switch rec.Kind {
	case domain.KindMovie:
		type pair struct{ src, dst string }
		pairs := make([]pair, 0, len(rec.Files))
		for src, dst := range rec.Files {
			pairs = append(pairs, pair{src, dst})
		}
		sort.Slice(pairs, func(a, b int) bool { return pairs[a].dst < pairs[b].dst })
		for i, p := range pairs {
			ext := strings.ToLower(filepath.Ext(p.dst))
			dst := filepath.Join(newTarget, s.namer.MovieFile(meta, i, len(pairs), ext))
			if err := s.moveLinked(p.dst, dst); err != nil {
				return nil, err
			}
			newFiles[p.src] = dst
		}

	case domain.KindSeries:
		eps := make([]domain.EpisodeRef, len(rec.Episodes))
		copy(eps, rec.Episodes)
		sort.SliceStable(eps, func(a, b int) bool {
			if eps[a].Season != eps[b].Season {
				return eps[a].Season < eps[b].Season
			}
			if eps[a].Episode != eps[b].Episode {
				return eps[a].Episode < eps[b].Episode
			}
			return eps[a].File < eps[b].File
		})
		for _, ep := range eps {
			oldDst, ok := rec.Files[ep.File]
			if !ok {
				continue
			}
			season := ep.Season
			if season <= 0 {
				season = meta.Season
			}
			if season <= 0 {
				season = 1
			}
			ep.Season = season
			ext := strings.ToLower(filepath.Ext(oldDst))
			dst := filepath.Join(newTarget, s.namer.SeasonFolder(season), s.namer.SeriesFile(meta, ep, ext))
			if err := s.moveLinked(oldDst, dst); err != nil {
				return nil, err
			}
			newFiles[ep.File] = dst
			newEpisodes = append(newEpisodes, ep)
		}
	}

	rec.Files = newFiles
	rec.Episodes = newEpisodes
	oldTarget := rec.TargetDir
	rec.TargetDir = newTarget
	rec.Meta = meta

	// Clean up directories left behind by renames.
	if inPlace {
		for dir := range oldSeasonDirs {
			if err := s.linker.PruneEmptyDirs(dir, rec.TargetDir); err != nil {
				return nil, err
			}
		}
	} else {
		if err := s.linker.PruneEmptyDirs(oldTarget, parent); err != nil {
			return nil, err
		}
	}

	if err := s.replaceRecord(rec); err != nil {
		return nil, err
	}
	return &rec, nil
}

// DeleteRecord removes every hardlink of the record and prunes the empty
// destination folders, then forgets the record.
func (s *Service) DeleteRecord(rec domain.LinkRecord) error {
	var errs []error
	dirs := map[string]bool{}
	for _, dst := range rec.Files {
		if err := s.linker.Unlink(dst); err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
		}
		dirs[filepath.Dir(dst)] = true
	}
	for dir := range dirs {
		if err := s.linker.PruneEmptyDirs(dir, rec.TargetDir); err != nil {
			errs = append(errs, err)
		}
	}
	if err := s.linker.PruneEmptyDirs(rec.TargetDir, filepath.Dir(rec.TargetDir)); err != nil {
		errs = append(errs, err)
	}

	links, err := s.links.LoadLinks()
	if err != nil {
		errs = append(errs, err)
		return errors.Join(errs...)
	}
	kept := make([]domain.LinkRecord, 0, len(links))
	for _, l := range links {
		if l.ID != rec.ID {
			kept = append(kept, l)
		}
	}
	if err := s.links.SaveLinks(kept); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// ensureLink creates dst as a hardlink of src, tolerating an identical
// link that already exists (idempotent re-link) and refusing to clobber a
// different file.
func (s *Service) ensureLink(src, dst string) error {
	same, err := s.linker.SameFile(src, dst)
	if err == nil {
		if same {
			return nil
		}
		return fmt.Errorf("destination already exists: %s", dst)
	}
	return s.linker.Link(src, dst)
}

// moveLinked renames an existing hardlink, refusing to overwrite an
// unrelated file at the destination.
func (s *Service) moveLinked(oldDst, newDst string) error {
	if oldDst == newDst {
		return nil
	}
	if err := s.linker.MkdirAll(filepath.Dir(newDst)); err != nil {
		return err
	}
	same, err := s.linker.SameFile(oldDst, newDst)
	if err == nil {
		if same {
			return nil
		}
		return fmt.Errorf("destination already exists: %s", newDst)
	}
	return s.linker.Rename(oldDst, newDst)
}

// replaceRecord upserts a record by ID.
func (s *Service) replaceRecord(rec domain.LinkRecord) error {
	links, err := s.links.LoadLinks()
	if err != nil {
		return err
	}
	replaced := false
	for i := range links {
		if links[i].ID == rec.ID {
			links[i] = rec
			replaced = true
			break
		}
	}
	if !replaced {
		links = append(links, rec)
	}
	return s.links.SaveLinks(links)
}
