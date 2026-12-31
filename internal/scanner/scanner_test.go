package scanner

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/fragoler/linkrr/internal/domain"
	"github.com/fragoler/linkrr/internal/parser"
)

func writeTree(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for rel, content := range files {
		path := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestScanClassifiesMovieAndSeries(t *testing.T) {
	root := writeTree(t, map[string]string{
		"movies/Dune.2021.1080p.BluRay.x264-GRP/Dune.2021.1080p.BluRay.x264-GRP.mkv": "v",
		"series/Show.S01.1080p.WEB-DL/Show.S01E01.1080p.mkv":                         "v",
		"series/Show.S01.1080p.WEB-DL/Show.S01E02.1080p.mkv":                         "v",
		"series/Show.S01.1080p.WEB-DL/Show.S01E03.1080p.mkv":                         "v",
		"series/Show.S01.1080p.WEB-DL/sample.mkv":                                    "noise",
	})
	s := New(parser.New())
	items, err := s.Scan(t.Context(), []domain.CategoryMapping{
		{Category: "movies", Source: filepath.Join(root, "movies"), Target: "/m", Kind: domain.KindMovie},
		{Category: "series", Source: filepath.Join(root, "series"), Target: "/s", Kind: domain.KindSeries},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 {
		t.Fatalf("Scan returned %d items, want 2: %+v", len(items), items)
	}

	var movie, series *domain.ScannedItem
	for i := range items {
		switch items[i].Meta.Kind {
		case domain.KindMovie:
			movie = &items[i]
		case domain.KindSeries:
			series = &items[i]
		}
	}
	if movie == nil || movie.Meta.Title != "Dune" || movie.Meta.Year != 2021 || len(movie.Files) != 1 {
		t.Errorf("movie item wrong: %+v", movie)
	}
	if series == nil || series.Meta.Title != "Show" || series.Meta.Season != 1 || len(series.Files) != 3 {
		t.Errorf("series item wrong: %+v", series)
	}
	if series != nil {
		if series.Files[0].Episode != 1 || series.Files[2].Episode != 3 {
			t.Errorf("episodes not ordered: %+v", series.Files)
		}
	}
}

func TestScanAnimeEpisodeMarkerInFileName(t *testing.T) {
	root := writeTree(t, map[string]string{
		"anime/[SubsPlease] Title - 08 (1080p)/[SubsPlease] Title - 08 (1080p).mkv": "v",
	})
	s := New(parser.New())
	items, err := s.Scan(t.Context(), []domain.CategoryMapping{
		{Category: "anime", Source: filepath.Join(root, "anime"), Target: "/a", Kind: domain.KindSeries},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Fatalf("got %d items: %+v", len(items), items)
	}
	it := items[0]
	if it.Meta.Kind != domain.KindSeries || it.Meta.Season != 1 {
		t.Errorf("meta wrong: %+v", it.Meta)
	}
	if len(it.Files) != 1 || it.Files[0].Episode != 8 {
		t.Errorf("files wrong: %+v", it.Files)
	}
}

func TestScanMissingSourceIsReported(t *testing.T) {
	s := New(parser.New())
	_, err := s.Scan(t.Context(), []domain.CategoryMapping{
		{Category: "x", Source: filepath.Join(t.TempDir(), "gone"), Target: "/m", Kind: domain.KindMovie},
	})
	if err == nil {
		t.Error("expected error for missing source dir")
	}
}

// Loose video files directly inside the category root are one release
// each, named after the file — never after the category folder (which
// used to produce a phantom series titled after the directory).
func TestScanLooseFilesInCategoryRoot(t *testing.T) {
	root := writeTree(t, map[string]string{
		"movies/A.Dog's.Purpose.2017.1080p.BluRay.DD5.1.x264-Kyle.mkv": "v",
		"movies/Rashomon.1950.CC.BDRemux. rutracker.mkv":               "v",
		"movies/Show - 05.mkv":                                         "v",
		"movies/notes.txt":                                             "x",
	})
	s := New(parser.New())
	items, err := s.Scan(t.Context(), []domain.CategoryMapping{
		{Category: "movies", Source: filepath.Join(root, "movies"), Target: "/m", Kind: domain.KindMovie},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 3 {
		t.Fatalf("got %d items, want 3 (no phantom series): %+v", len(items), items)
	}
	byTitle := make(map[string]domain.ScannedItem, len(items))
	for _, it := range items {
		if it.Category != "movies" {
			t.Errorf("category not propagated: %+v", it)
		}
		byTitle[it.Meta.Title] = it
	}

	movie := byTitle["A Dog's Purpose"]
	if movie.Meta.Kind != domain.KindMovie || movie.Meta.Year != 2017 ||
		movie.Meta.Quality != "1080p" || len(movie.Files) != 1 {
		t.Errorf("movie wrong: %+v", movie)
	}
	rashomon := byTitle["Rashomon"]
	if rashomon.Meta.Kind != domain.KindMovie || rashomon.Meta.Year != 1950 ||
		rashomon.Meta.Source != "BluRay" {
		t.Errorf("rashomon wrong: %+v", rashomon)
	}
	episode := byTitle["Show"]
	if episode.Meta.Kind != domain.KindSeries || len(episode.Files) != 1 ||
		episode.Files[0].Episode != 5 || episode.Files[0].Season != 1 {
		t.Errorf("episode wrong: %+v", episode)
	}
}
