package store

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/fragoler/linkrr/internal/domain"
)

func TestMappingsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := []domain.CategoryMapping{
		{Category: "movies", Source: "/dl/movies", Target: "/media/movies", Kind: domain.KindMovie},
		{Category: "anime", Source: "/dl/anime", Target: "/media/anime", Kind: domain.KindSeries},
	}
	if err := s.SaveMappings(want); err != nil {
		t.Fatal(err)
	}
	got, err := s.LoadMappings()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(want) || got[1].Category != "anime" || got[0].Kind != domain.KindMovie {
		t.Errorf("round trip mismatch: %+v", got)
	}
}

func TestLinksRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := []domain.LinkRecord{{
		ID:        "abc",
		ItemKey:   "k\x001",
		SourceDir: "/dl/x",
		TargetDir: "/media/x",
		Kind:      domain.KindSeries,
		Files:     map[string]string{"/dl/x/a.mkv": "/media/x/Season 01/a - S01E01.mkv"},
		Episodes:  []domain.EpisodeRef{{File: "/dl/x/a.mkv", Season: 1, Episode: 1}},
		Meta:      domain.Meta{Title: "X", Year: 2020, Kind: domain.KindSeries, Season: 1},
		CreatedAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
	}}
	if err := s.SaveLinks(want); err != nil {
		t.Fatal(err)
	}
	got, err := s.LoadLinks()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Files["/dl/x/a.mkv"] != want[0].Files["/dl/x/a.mkv"] ||
		len(got[0].Episodes) != 1 || got[0].CreatedAt != want[0].CreatedAt {
		t.Errorf("round trip mismatch: %+v", got)
	}
}

func TestMissingFilesAreEmpty(t *testing.T) {
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	mappings, err := s.LoadMappings()
	if err != nil || mappings != nil {
		t.Errorf("LoadMappings = %+v, %v; want nil, nil", mappings, err)
	}
	links, err := s.LoadLinks()
	if err != nil || links != nil {
		t.Errorf("LoadLinks = %+v, %v; want nil, nil", links, err)
	}
}

func TestCorruptedFileIsReported(t *testing.T) {
	dir := t.TempDir()
	s, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	bad := filepath.Join(dir, "mappings.json")
	if err := os.WriteFile(bad, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := s.LoadMappings(); err == nil {
		t.Error("expected error for corrupted mappings.json")
	}
}
