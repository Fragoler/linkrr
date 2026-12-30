package naming

import (
	"testing"

	"github.com/fragoler/linkrr/internal/domain"
)

func namer() Namer { return NewJellyfin() }

func TestMovieNaming(t *testing.T) {
	meta := domain.Meta{Title: "Dune: Part Two", Year: 2024, Quality: "2160p", Kind: domain.KindMovie}
	n := namer()
	if got, want := n.MovieFolder(meta), "Dune Part Two (2024)"; got != want {
		t.Errorf("MovieFolder = %q, want %q", got, want)
	}
	if got, want := n.MovieFile(meta, 0, 1, ".mkv"), "Dune Part Two (2024) [2160p].mkv"; got != want {
		t.Errorf("MovieFile = %q, want %q", got, want)
	}
	if got, want := n.MovieFile(meta, 1, 2, ".MKV"), "Dune Part Two (2024) [2160p] - part2.mkv"; got != want {
		t.Errorf("MovieFile multi = %q, want %q", got, want)
	}
}

func TestSeriesNaming(t *testing.T) {
	meta := domain.Meta{Title: "Severance", Year: 2022, Quality: "1080p", Kind: domain.KindSeries}
	ep := domain.EpisodeRef{Season: 1, Episode: 5}
	n := namer()
	if got, want := n.SeriesFolder(meta), "Severance (2022)"; got != want {
		t.Errorf("SeriesFolder = %q, want %q", got, want)
	}
	if got, want := n.SeasonFolder(1), "Season 01"; got != want {
		t.Errorf("SeasonFolder = %q, want %q", got, want)
	}
	if got, want := n.SeasonFolder(0), "Season 01"; got != want {
		t.Errorf("SeasonFolder(0) = %q, want %q", got, want)
	}
	if got, want := n.SeriesFile(meta, ep, ".mkv"), "Severance (2022) - S01E05 [1080p].mkv"; got != want {
		t.Errorf("SeriesFile = %q, want %q", got, want)
	}
	multi := domain.EpisodeRef{Season: 2, Episode: 3, EndEpisode: 4}
	if got, want := n.SeriesFile(meta, multi, ".mkv"), "Severance (2022) - S02E03-E04 [1080p].mkv"; got != want {
		t.Errorf("SeriesFile multi = %q, want %q", got, want)
	}
}

func TestSanitize(t *testing.T) {
	tests := []struct{ in, want string }{
		{`a<b>c:"d/e\f?g*h|i`, "a b c d e f g h i"},
		{"  spaced   out  ", "spaced out"},
		{"trailing dots...", "trailing dots"},
		{"", ""},
	}
	for _, tt := range tests {
		if got := Sanitize(tt.in); got != tt.want {
			t.Errorf("Sanitize(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestMissingTitleFallsBack(t *testing.T) {
	meta := domain.Meta{Kind: domain.KindMovie}
	if got, want := namer().MovieFolder(meta), "Unknown"; got != want {
		t.Errorf("MovieFolder = %q, want %q", got, want)
	}
}
