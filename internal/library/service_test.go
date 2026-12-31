package library

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/fragoler/linkrr/internal/domain"
	"github.com/fragoler/linkrr/internal/naming"
	"github.com/fragoler/linkrr/internal/parser"
)

// --- test fakes -----------------------------------------------------------

type fakeMappings struct{ items []domain.CategoryMapping }

func (f *fakeMappings) LoadMappings() ([]domain.CategoryMapping, error) { return f.items, nil }
func (f *fakeMappings) SaveMappings(m []domain.CategoryMapping) error   { f.items = m; return nil }

type fakeLinks struct{ items []domain.LinkRecord }

func (f *fakeLinks) LoadLinks() ([]domain.LinkRecord, error) { return f.items, nil }
func (f *fakeLinks) SaveLinks(l []domain.LinkRecord) error   { f.items = l; return nil }

type fakeScanner struct{ items []domain.ScannedItem }

func (f fakeScanner) Scan(ctx context.Context, mappings []domain.CategoryMapping) ([]domain.ScannedItem, error) {
	return f.items, nil
}

// newTestService builds a service over temp directories.
func newTestService(t *testing.T, items []domain.ScannedItem) (*Service, *fakeLinks, string, string) {
	t.Helper()
	root := t.TempDir()
	source := filepath.Join(root, "qbit")
	target := filepath.Join(root, "jellyfin")
	p := parser.New()
	svc := NewService(
		fakeScanner{items},
		naming.NewJellyfin(),
		p,
		&fakeMappings{items: []domain.CategoryMapping{{
			Category: "movies", Source: source, Target: target, Kind: domain.KindMovie,
		}}},
		&fakeLinks{},
		NewLinker(),
	)
	return svc, svc.links.(*fakeLinks), source, target
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func movieItem(sourceDir string) domain.ScannedItem {
	file := filepath.Join(sourceDir, "Dune.2021.1080p.BluRay.x264-GRP.mkv")
	return domain.ScannedItem{
		SourceDir: sourceDir,
		Files:     []domain.EpisodeRef{{File: file}},
		Meta: domain.Meta{Title: "Dune", Year: 2021, Quality: "1080p",
			Source: "BluRay", Codec: "x264", Group: "GRP", Kind: domain.KindMovie},
	}
}

func seriesItem(sourceDir string) domain.ScannedItem {
	item := domain.ScannedItem{SourceDir: sourceDir}
	for _, n := range []string{"Show.S01E01.720p.mkv", "Show.S01E02.720p.mkv"} {
		item.Files = append(item.Files, domain.EpisodeRef{
			File: filepath.Join(sourceDir, n), Season: 1,
			Episode: len(item.Files) + 1,
		})
	}
	item.Meta = domain.Meta{Title: "Show", Year: 2022, Quality: "720p", Kind: domain.KindSeries, Season: 1}
	return item
}

func mapping(source, target string) domain.CategoryMapping {
	return domain.CategoryMapping{Category: "movies", Source: source, Target: target, Kind: domain.KindMovie}
}

// --- tests ----------------------------------------------------------------

func TestLinkMovieCreatesHardlink(t *testing.T) {
	svc, links, source, target := newTestService(t, nil)
	item := movieItem(filepath.Join(source, "Dune.2021"))
	if err := os.MkdirAll(item.SourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, item.Files[0].File, "video")

	rec, err := svc.Link(item, mapping(source, target), item.Meta)
	if err != nil {
		t.Fatal(err)
	}
	dst := rec.Files[item.Files[0].File]
	want := filepath.Join(target, "Dune (2021)", "Dune (2021) [1080p].mkv")
	if dst != want {
		t.Fatalf("dst = %q, want %q", dst, want)
	}
	same, err := NewLinker().SameFile(item.Files[0].File, dst)
	if err != nil || !same {
		t.Errorf("destination is not a hardlink of the source: %v, %v", same, err)
	}
	if len(links.items) != 1 || links.items[0].ID != rec.ID {
		t.Errorf("record not persisted: %+v", links.items)
	}
}

func TestLinkIsIdempotent(t *testing.T) {
	svc, _, source, target := newTestService(t, nil)
	item := movieItem(filepath.Join(source, "Dune.2021"))
	writeFile(t, item.Files[0].File, "video")
	m := mapping(source, target)
	if _, err := svc.Link(item, m, item.Meta); err != nil {
		t.Fatal(err)
	}
	rec2, err := svc.Link(item, m, item.Meta)
	if err != nil {
		t.Fatalf("re-link must succeed idempotently: %v", err)
	}
	if rec2.ID != domain.NewID(item.Key()) {
		t.Errorf("unexpected id %q", rec2.ID)
	}
}

func TestLinkRefusesDifferentFileAtDestination(t *testing.T) {
	svc, _, source, target := newTestService(t, nil)
	item := movieItem(filepath.Join(source, "Dune.2021"))
	writeFile(t, item.Files[0].File, "video")
	dst := filepath.Join(target, "Dune (2021)", "Dune (2021) [1080p].mkv")
	writeFile(t, dst, "something else")

	if _, err := svc.Link(item, mapping(source, target), item.Meta); err == nil {
		t.Fatal("expected error when destination exists with different content")
	}
}

func TestPendingExcludesLinkedItems(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "qbit")
	target := filepath.Join(root, "jellyfin")
	item := movieItem(filepath.Join(source, "Dune.2021"))
	writeFile(t, item.Files[0].File, "video")
	svc, _, _, _ := newTestService(t, []domain.ScannedItem{item})

	pending, err := svc.Pending()
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 1 {
		t.Fatalf("pending = %d, want 1", len(pending))
	}
	if _, err := svc.Link(item, mapping(source, target), item.Meta); err != nil {
		t.Fatal(err)
	}
	pending, err = svc.Pending()
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 0 {
		t.Fatalf("pending after link = %d, want 0", len(pending))
	}
}

// Items whose files are already hardlinked under the mapped library are
// recognized as done even without any LinkRecord (links made manually or
// by older runs).
func TestPendingRecognizesExistingHardlinksOnDisk(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "qbit")
	target := filepath.Join(root, "jellyfin")
	item := movieItem(filepath.Join(source, "Dune.2021"))
	item.Category = "movies"
	writeFile(t, item.Files[0].File, "video")

	svc := NewService(
		fakeScanner{items: []domain.ScannedItem{item}},
		naming.NewJellyfin(),
		parser.New(),
		&fakeMappings{items: []domain.CategoryMapping{
			{Category: "movies", Source: source, Target: target, Kind: domain.KindMovie},
		}},
		&fakeLinks{},
		NewLinker(),
	)

	// Manually create the destination hardlink, as the user's library has.
	dst := filepath.Join(target, "Dune (2021)", "Dune (2021) [1080p].mkv")
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(item.Files[0].File, dst); err != nil {
		t.Fatal(err)
	}

	pending, err := svc.Pending()
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 0 {
		t.Fatalf("pending with existing hardlink = %d, want 0: %+v", len(pending), pending)
	}

	// Break the link: the item becomes pending again.
	if err := os.Remove(dst); err != nil {
		t.Fatal(err)
	}
	pending, err = svc.Pending()
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 1 {
		t.Fatalf("pending after removing the link = %d, want 1", len(pending))
	}
}

// An unrelated file at the destination must not hide the item.
func TestPendingIgnoresNonLinkedLookalikes(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "qbit")
	target := filepath.Join(root, "jellyfin")
	item := movieItem(filepath.Join(source, "Dune.2021"))
	item.Category = "movies"
	writeFile(t, item.Files[0].File, "video")

	dst := filepath.Join(target, "Dune (2021)", "Dune (2021) [1080p].mkv")
	writeFile(t, dst, "different content")

	svc := NewService(
		fakeScanner{items: []domain.ScannedItem{item}},
		naming.NewJellyfin(),
		parser.New(),
		&fakeMappings{items: []domain.CategoryMapping{
			{Category: "movies", Source: source, Target: target, Kind: domain.KindMovie},
		}},
		&fakeLinks{},
		NewLinker(),
	)
	pending, err := svc.Pending()
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 1 {
		t.Fatalf("pending = %d, want 1 (same name, different inode)", len(pending))
	}
}

// Records() must surface manually created hardlinks as editable records.
func TestRecordsDiscoversDiskMovieLink(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "qbit")
	target := filepath.Join(root, "jellyfin")
	item := movieItem(filepath.Join(source, "Dune.2021"))
	item.Category = "movies"
	writeFile(t, item.Files[0].File, "video")

	dst := filepath.Join(target, "Dune (2021)", "Dune (2021) [1080p].mkv")
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(item.Files[0].File, dst); err != nil {
		t.Fatal(err)
	}

	svc := NewService(
		fakeScanner{items: []domain.ScannedItem{item}},
		naming.NewJellyfin(),
		parser.New(),
		&fakeMappings{items: []domain.CategoryMapping{
			{Category: "movies", Source: source, Target: target, Kind: domain.KindMovie},
		}},
		&fakeLinks{},
		NewLinker(),
	)

	records, err := svc.Records()
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 {
		t.Fatalf("records = %d, want 1: %+v", len(records), records)
	}
	rec := records[0]
	if rec.TargetDir != filepath.Join(target, "Dune (2021)") {
		t.Errorf("target dir = %q", rec.TargetDir)
	}
	if rec.Kind != domain.KindMovie || rec.Meta.Title != "Dune" ||
		rec.Meta.Year != 2021 || rec.Meta.Quality != "1080p" {
		t.Errorf("meta wrong: %+v", rec.Meta)
	}
	if rec.Files[item.Files[0].File] != dst {
		t.Errorf("files wrong: %+v", rec.Files)
	}
	if rec.ID != domain.NewID(item.Key()) {
		t.Errorf("id %q does not match the item key id %q", rec.ID, domain.NewID(item.Key()))
	}
}

// Series links grouped under their show folder keep episode coordinates,
// and linking the same item later must not duplicate the record.
func TestRecordsDiscoversDiskSeriesLinks(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "qbit")
	target := filepath.Join(root, "jellyfin")
	item := seriesItem(filepath.Join(source, "Show.S01"))
	item.Category = "tv"
	for _, f := range item.Files {
		writeFile(t, f.File, "video")
	}

	seasonDir := filepath.Join(target, "Show (2022)", "Season 01")
	if err := os.MkdirAll(seasonDir, 0o755); err != nil {
		t.Fatal(err)
	}
	dst1 := filepath.Join(seasonDir, "Show (2022) - S01E01 [720p].mkv")
	dst2 := filepath.Join(seasonDir, "Show (2022) - S01E02 [720p].mkv")
	if err := os.Link(item.Files[0].File, dst1); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(item.Files[1].File, dst2); err != nil {
		t.Fatal(err)
	}

	m := domain.CategoryMapping{Category: "tv", Source: source, Target: target, Kind: domain.KindSeries}
	svc := NewService(
		fakeScanner{items: []domain.ScannedItem{item}},
		naming.NewJellyfin(),
		parser.New(),
		&fakeMappings{items: []domain.CategoryMapping{m}},
		&fakeLinks{},
		NewLinker(),
	)

	records, err := svc.Records()
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 {
		t.Fatalf("records = %d, want 1: %+v", len(records), records)
	}
	rec := records[0]
	if rec.Kind != domain.KindSeries || rec.Meta.Title != "Show" || rec.Meta.Season != 1 {
		t.Errorf("meta wrong: %+v", rec.Meta)
	}
	if rec.TargetDir != filepath.Join(target, "Show (2022)") {
		t.Errorf("target dir = %q", rec.TargetDir)
	}
	if len(rec.Episodes) != 2 || rec.Episodes[0].Episode != 1 || rec.Episodes[1].Episode != 2 {
		t.Errorf("episodes wrong: %+v", rec.Episodes)
	}

	// Linking through the service adopts the same ID: no duplicates.
	if _, err := svc.Link(item, m, item.Meta); err != nil {
		t.Fatal(err)
	}
	records, err = svc.Records()
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 {
		t.Fatalf("records after link = %d, want 1 (merged by ID)", len(records))
	}
}

func TestLinkSeriesCreatesSeasonFolders(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "qbit")
	target := filepath.Join(root, "jellyfin")
	svc, _, _, _ := newTestService(t, nil)
	item := seriesItem(filepath.Join(source, "Show.S01"))
	for _, f := range item.Files {
		writeFile(t, f.File, "video")
	}
	rec, err := svc.Link(item, mapping(source, target), item.Meta)
	if err != nil {
		t.Fatal(err)
	}
	dst1 := rec.Files[item.Files[0].File]
	want1 := filepath.Join(target, "Show (2022)", "Season 01", "Show (2022) - S01E01 [720p].mkv")
	if dst1 != want1 {
		t.Fatalf("dst = %q, want %q", dst1, want1)
	}
	same, err := NewLinker().SameFile(item.Files[0].File, dst1)
	if err != nil || !same {
		t.Errorf("not a hardlink: %v %v", same, err)
	}
	if len(rec.Episodes) != 2 || rec.Episodes[1].Episode != 2 {
		t.Errorf("episodes wrong: %+v", rec.Episodes)
	}
}

func TestUpdateRecordRenamesLinks(t *testing.T) {
	svc, links, source, target := newTestService(t, nil)
	item := movieItem(filepath.Join(source, "Dune.2021"))
	writeFile(t, item.Files[0].File, "video")
	rec, err := svc.Link(item, mapping(source, target), item.Meta)
	if err != nil {
		t.Fatal(err)
	}

	updated, err := svc.UpdateRecord(*rec, domain.Meta{Title: "Dune", Year: 1984, Quality: "1080p", Kind: domain.KindMovie})
	if err != nil {
		t.Fatal(err)
	}
	newDst := updated.Files[item.Files[0].File]
	want := filepath.Join(target, "Dune (1984)", "Dune (1984) [1080p].mkv")
	if newDst != want {
		t.Fatalf("renamed dst = %q, want %q", newDst, want)
	}
	if _, err := os.Stat(filepath.Join(target, "Dune (2021)")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("old folder still exists: %v", err)
	}
	same, err := NewLinker().SameFile(item.Files[0].File, newDst)
	if err != nil || !same {
		t.Errorf("renamed file lost its link: %v %v", same, err)
	}
	if links.items[0].TargetDir != filepath.Join(target, "Dune (1984)") {
		t.Errorf("record target = %q", links.items[0].TargetDir)
	}
}

func TestDeleteRecordRemovesLinksAndFolders(t *testing.T) {
	svc, links, source, target := newTestService(t, nil)
	item := seriesItem(filepath.Join(source, "Show.S01"))
	for _, f := range item.Files {
		writeFile(t, f.File, "video")
	}
	rec, err := svc.Link(item, mapping(source, target), item.Meta)
	if err != nil {
		t.Fatal(err)
	}

	if err := svc.DeleteRecord(*rec); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(target, "Show (2022)")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("target folder survived: %v", err)
	}
	if len(links.items) != 0 {
		t.Errorf("record survived: %+v", links.items)
	}
	// sources must survive
	for _, f := range item.Files {
		if _, err := os.Stat(f.File); err != nil {
			t.Errorf("source deleted: %v", err)
		}
	}
}
