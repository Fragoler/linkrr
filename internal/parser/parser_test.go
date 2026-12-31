package parser

import (
	"testing"

	"github.com/fragoler/linkrr/internal/domain"
)

func TestParseMovies(t *testing.T) {
	tests := []struct {
		name string
		want domain.Meta
	}{
		{
			name: "The.Matrix.1999.1080p.BluRay.x264-GROUP",
			want: domain.Meta{Title: "The Matrix", Year: 1999, Quality: "1080p",
				Source: "BluRay", Codec: "x264", Group: "GROUP", Kind: domain.KindMovie},
		},
		{
			name: "Interstellar (2014) [2160p] [WEB-DL] [x265]",
			want: domain.Meta{Title: "Interstellar", Year: 2014, Quality: "2160p",
				Source: "WEB-DL", Codec: "x265", Kind: domain.KindMovie},
		},
		{
			name: "argo.2012.720p.web-dl.h.264-kgt",
			want: domain.Meta{Title: "Argo", Year: 2012, Quality: "720p",
				Source: "WEB-DL", Codec: "x264", Group: "kgt", Kind: domain.KindMovie},
		},
		{
			name: "Movie.2019.2160p.UHD.BluRay.DTS-HD.5.1.x265-GROUP",
			want: domain.Meta{Title: "Movie", Year: 2019, Quality: "2160p",
				Source: "BluRay", Codec: "x265", Group: "GROUP", Kind: domain.KindMovie},
		},
		{
			name: "SEVEN.THE.DARK.SIDE.1995.REMASTERED.1080p.BLU-RAY.X264-GROUP",
			want: domain.Meta{Title: "Seven The Dark Side", Year: 1995, Edition: "Remastered",
				Quality: "1080p", Source: "BluRay", Codec: "x264", Group: "GROUP", Kind: domain.KindMovie},
		},
		{
			name: "[tRuAVC]Tsubaki_Sanjuro_1962_BDRip_448p_x264.mkv",
			want: domain.Meta{Title: "Tsubaki Sanjuro", Year: 1962, Quality: "448p",
				Source: "BluRay", Codec: "x264", Group: "tRuAVC", Kind: domain.KindMovie},
		},
		{
			name: "[Beatrice-Raws] Kimi no Na wa (Your Name) [DCPrip 1922x1080 HEVC EAC3].mkv",
			want: domain.Meta{Title: "Kimi no Na wa (Your Name)", Quality: "1080p",
				Codec: "x265", Group: "Beatrice-Raws", Kind: domain.KindMovie},
		},
		{
			name: "SEVEN SAMURAI (The Criterion Collection 2024 4K UHD).mkv",
			want: domain.Meta{Title: "Seven Samurai", Year: 2024, Quality: "2160p",
				Kind: domain.KindMovie},
		},
		{
			name: "Mononoke Hime (Princess Mononoke) UHD BD REMUX DV.mkv",
			want: domain.Meta{Title: "Mononoke Hime (Princess Mononoke)", Quality: "2160p",
				Source: "BluRay", Kind: domain.KindMovie},
		},
		{
			name: "Godfather [1972 HDRip 2022 Edition SV-Dubl].avi",
			want: domain.Meta{Title: "Godfather", Year: 1972, Source: "HDRip", Kind: domain.KindMovie},
		},
		{
			name: "Terminator.1.Терминатор.1984.Extended.Fan.Cut.Edition.BDRip.720p.x264-Goblin,Сербин.mkv",
			want: domain.Meta{Title: "Terminator 1 Терминатор", Year: 1984, Edition: "Extended",
				Quality: "720p", Source: "BluRay", Codec: "x264", Kind: domain.KindMovie},
		},
		{
			name: "True Grit Open Matte WEB-DL 1080p.mkv",
			want: domain.Meta{Title: "True Grit Open Matte", Quality: "1080p",
				Source: "WEB-DL", Kind: domain.KindMovie},
		},
		{
			name: "12 разгневанных мужчин (1957) BDRemux 1080p.mkv",
			want: domain.Meta{Title: "12 разгневанных мужчин", Year: 1957, Quality: "1080p",
				Source: "BluRay", Kind: domain.KindMovie},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := New().Parse(tt.name)
			if got.Title != tt.want.Title || got.Year != tt.want.Year ||
				got.Quality != tt.want.Quality || got.Source != tt.want.Source ||
				got.Codec != tt.want.Codec || got.Edition != tt.want.Edition ||
				got.Group != tt.want.Group || got.Kind != tt.want.Kind {
				t.Errorf("Parse() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestParseSeries(t *testing.T) {
	tests := []struct {
		name string
		want domain.Meta
	}{
		{
			name: "Show.S01E05.720p.WEB-DL.x264-RARBG",
			want: domain.Meta{Title: "Show", Season: 1, Quality: "720p",
				Source: "WEB-DL", Codec: "x264", Group: "RARBG", Kind: domain.KindSeries},
		},
		{
			name: "[SubsPlease] Jujutsu Kaisen - 08 (1080p) [HEVC]",
			want: domain.Meta{Title: "Jujutsu Kaisen", Season: 1, Quality: "1080p",
				Codec: "x265", Group: "SubsPlease", Kind: domain.KindSeries},
		},
		{
			name: "Show.2021.S01E01.1080p.WEBRip.x265",
			want: domain.Meta{Title: "Show", Year: 2021, Season: 1, Quality: "1080p",
				Source: "WEBRip", Codec: "x265", Kind: domain.KindSeries},
		},
		{
			name: "Game.of.Thrones.S03.1080p.BluRay.x264",
			want: domain.Meta{Title: "Game of Thrones", Season: 3, Quality: "1080p",
				Source: "BluRay", Codec: "x264", Kind: domain.KindSeries},
		},
		{
			name: "1x05 - Show Name",
			want: domain.Meta{Title: "Show Name", Season: 1, Kind: domain.KindSeries},
		},
		{
			name: "The.Big.Bang.Theory.S01.720p",
			want: domain.Meta{Title: "The Big Bang Theory", Season: 1, Quality: "720p",
				Kind: domain.KindSeries},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := New().Parse(tt.name)
			if got.Title != tt.want.Title || got.Year != tt.want.Year ||
				got.Season != tt.want.Season || got.Quality != tt.want.Quality ||
				got.Source != tt.want.Source || got.Codec != tt.want.Codec ||
				got.Group != tt.want.Group || got.Kind != tt.want.Kind {
				t.Errorf("Parse() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestParseFile(t *testing.T) {
	tests := []struct {
		file    string
		season  int
		episode int
		end     int
	}{
		{"Show.S01E05.720p.mkv", 1, 5, 0},
		{"Show.S01E01-E02.1080p.mkv", 1, 1, 2},
		{"Show.S02E10E11.mkv", 2, 10, 11},
		{"Show - 08 [1080p].mkv", 1, 8, 0},
		{"unknown.episode.mkv", 3, 7, 0},                         // falls back to provided coords
		{"Movie.2019.2160p.BluRay.DTS-HD.5.1.x265.mkv", 1, 7, 0}, // 5.1 must not win
	}
	p := New()
	for _, tt := range tests {
		got := p.ParseFile(tt.file, tt.season, tt.episode)
		if got.Season != tt.season || got.Episode != tt.episode || got.EndEpisode != tt.end {
			t.Errorf("ParseFile(%q) = S%dE%d (end %d), want S%dE%d (end %d)",
				tt.file, got.Season, got.Episode, got.EndEpisode, tt.season, tt.episode, tt.end)
		}
		if got.File != tt.file {
			t.Errorf("ParseFile(%q).File = %q", tt.file, got.File)
		}
	}
}

func TestParseAnchoredSeasonPack(t *testing.T) {
	got := New().Parse("Show.S02.1080p.WEB-DL")
	if got.Kind != domain.KindSeries || got.Season != 2 {
		t.Errorf("Parse() = %+v, want series season 2", got)
	}
}
