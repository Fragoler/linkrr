package tui

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/fragoler/linkrr/internal/domain"
)

// recordItem adapts a LinkRecord to the bubbles list widget.
type recordItem struct{ rec domain.LinkRecord }

func (r recordItem) Title() string {
	t := r.rec.Meta.Title
	if r.rec.Meta.Year > 0 {
		t += fmt.Sprintf(" (%d)", r.rec.Meta.Year)
	}
	return t
}

func (r recordItem) Description() string {
	parts := []string{r.rec.Kind.Label(), "→ " + r.rec.TargetDir, "← " + filepath.Base(r.rec.SourceDir)}
	parts = append(parts, r.rec.CreatedAt.Format("2006-01-02"))
	return strings.Join(parts, " · ")
}

func (r recordItem) FilterValue() string { return r.rec.Meta.Title + " " + r.rec.TargetDir }

// EditScreen is a master–detail screen: linked content on the left, the
// full metadata editor in a big card on the right. Enter moves focus
// into the card; hardlinks are renamed in place on ctrl+s.
type EditScreen struct {
	ctx        *uiContext
	list       list.Model
	records    []domain.LinkRecord
	detail     *metaForm // editor bound to the record at index shown
	shown      int       // index currently rendered in the detail card
	editing    bool      // the detail card owns the keyboard
	confirming bool
	width      int
	height     int
	leftW      int
	rightW     int
	paneH      int
}

func newEditScreen(ctx *uiContext) *EditScreen {
	l := list.New([]list.Item{}, list.NewDefaultDelegate(), 40, 20)
	l.Title = "Linked content"
	l.SetShowStatusBar(true)
	l.SetFilteringEnabled(true)
	l.SetShowHelp(false)
	l.Styles.NoItems = dimStyle
	return &EditScreen{ctx: ctx, list: l, shown: -1}
}

func (s *EditScreen) id() ScreenID { return ScreenEdit }

func (s *EditScreen) Init() tea.Cmd { return s.loadRecords() }

func (s *EditScreen) loadRecords() tea.Cmd {
	return func() tea.Msg {
		records, err := s.ctx.svc.Records()
		return recordsLoadedMsg{records: records, err: err}
	}
}

func (s *EditScreen) SetSize(w, h int) {
	s.width, s.height = w, h
	s.leftW, s.rightW = paneLayout(w)
	s.paneH = max(h-4, 4)
	s.list.SetSize(max(s.leftW-2, 10), max(s.paneH-2, 4))
}

func (s *EditScreen) Capturing() bool { return s.editing || s.confirming }

// syncDetail rebuilds the right card for the currently selected record.
func (s *EditScreen) syncDetail() {
	if ix := s.list.Index(); ix >= 0 && ix < len(s.records) {
		if ix != s.shown || s.detail == nil {
			s.detail = newMetaForm(s.records[ix].Meta, nil, false)
			s.shown = ix
		}
		return
	}
	s.detail, s.shown = nil, -1
}

func (s *EditScreen) Update(msg tea.Msg) (screen, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		s.SetSize(msg.Width, msg.Height)
		return s, nil

	case recordsLoadedMsg:
		s.editing = false
		if msg.err != nil {
			return s, s.ctx.flash("load failed: "+msg.err.Error(), true)
		}
		s.records = msg.records
		s.refreshList()
		s.shown = -1 // the collection changed; always rebuild the card
		s.syncDetail()
		return s, nil

	case updateDoneMsg:
		s.editing = false
		if msg.err != nil {
			return s, tea.Batch(s.ctx.flash("rename failed: "+msg.err.Error(), true), s.loadRecords())
		}
		return s, tea.Batch(s.ctx.flash("renamed ✓", false), s.loadRecords())

	case deleteDoneMsg:
		s.confirming = false
		if msg.err != nil {
			return s, tea.Batch(s.ctx.flash("delete failed: "+msg.err.Error(), true), s.loadRecords())
		}
		return s, tea.Batch(s.ctx.flash("links removed", false), s.loadRecords())

	case tea.KeyMsg:
		if s.confirming {
			switch msg.String() {
			case "y", "Y":
				return s, s.delete()
			default:
				s.confirming = false
				return s, nil
			}
		}
		// Right card focused: edit fields in place.
		if s.editing && s.detail != nil {
			switch msg.String() {
			case "esc":
				s.editing = false
				return s, nil
			case "ctrl+s":
				return s, s.submit()
			default:
				return s, s.detail.Update(msg)
			}
		}
		switch msg.String() {
		case "r":
			return s, s.loadRecords()
		case "e", "enter":
			s.syncDetail()
			if s.detail == nil {
				return s, nil
			}
			s.editing = true
			return s, s.detail.Focus()
		case "d":
			if s.list.Index() < len(s.records) {
				s.confirming = true
			}
			return s, nil
		}
	}

	var cmd tea.Cmd
	s.list, cmd = s.list.Update(msg)
	// Master–detail: navigation updates the right card live.
	if !s.editing && !s.confirming && s.list.Index() != s.shown {
		s.syncDetail()
	}
	return s, cmd
}

func (s *EditScreen) refreshList() {
	items := make([]list.Item, 0, len(s.records))
	for _, rec := range s.records {
		items = append(items, recordItem{rec})
	}
	_ = s.list.SetItems(items)
}

func (s *EditScreen) submit() tea.Cmd {
	if s.detail == nil || s.shown < 0 || s.shown >= len(s.records) {
		return nil
	}
	rec := s.records[s.shown]
	meta := s.detail.Meta()
	if meta.Title == "" {
		return s.ctx.flash("title must not be empty", true)
	}
	return func() tea.Msg {
		_, err := s.ctx.svc.UpdateRecord(rec, meta)
		return updateDoneMsg{err: err}
	}
}

func (s *EditScreen) delete() tea.Cmd {
	if s.list.Index() >= len(s.records) {
		return nil
	}
	rec := s.records[s.list.Index()]
	return func() tea.Msg {
		return deleteDoneMsg{err: s.ctx.svc.DeleteRecord(rec)}
	}
}

func (s *EditScreen) View() string {
	if s.confirming {
		return s.confirmView()
	}
	head := titleStyle.Render("Existing links") + "  " +
		dimStyle.Render(fmt.Sprintf("%d records", len(s.records)))

	left := panelStyle.Width(s.leftW).Height(s.paneH).Render(s.list.View())
	right := s.detailView()
	body := lipgloss.JoinHorizontal(lipgloss.Top, left, " ", right)

	help := helpStyle.Render("enter: edit in the right card · d: delete links · r: refresh · /: filter")
	if s.editing {
		help = helpStyle.Render("tab/↑↓: field · ←→: change choice · ctrl+s: apply rename · esc: back to list")
	}
	return lipgloss.JoinVertical(lipgloss.Left, head, body, help)
}

// detailView renders the big right-hand metadata card for the selected
// record.
func (s *EditScreen) detailView() string {
	if s.detail == nil || s.shown < 0 || s.shown >= len(s.records) {
		return panelStyle.Width(s.rightW).Height(s.paneH).
			Render(dimStyle.Render("\nSelect a record on the left\nand press Enter to edit its metadata."))
	}
	rec := s.records[s.shown]

	var b strings.Builder
	b.WriteString(previewHeaderStyle.Render("Metadata"))
	b.WriteString("\n\n")
	b.WriteString(s.detail.View())

	b.WriteString("\n\n")
	b.WriteString(previewHeaderStyle.Render("Links"))
	b.WriteString("\n")
	writeInfo(&b, "kind", rec.Kind.Label())
	writeInfo(&b, "target", rec.TargetDir)
	writeInfo(&b, "source", rec.SourceDir)
	writeInfo(&b, "created", rec.CreatedAt.Format("2006-01-02 15:04"))
	writeInfo(&b, "links", fmt.Sprintf("%d hardlink(s)", len(rec.Files)))

	b.WriteString("\n")
	b.WriteString(previewHeaderStyle.Render("Renamed destination"))
	b.WriteString("\n")
	s.writeRenamePreview(&b, rec)

	style := panelStyle
	if s.editing {
		style = focusedPanelStyle
	}
	return style.Width(s.rightW).Height(s.paneH).Render(b.String())
}

// writeRenamePreview shows where the record would live after the rename.
func (s *EditScreen) writeRenamePreview(b *strings.Builder, rec domain.LinkRecord) {
	meta := s.detail.Meta()
	namer := s.ctx.namer
	parent := filepath.Dir(rec.TargetDir)
	switch rec.Kind {
	case domain.KindMovie:
		folder := filepath.Join(parent, namer.MovieFolder(meta))
		writePreview(b, "folder", folder)
		writePreview(b, "file", filepath.Join(folder,
			namer.MovieFile(meta, 0, len(rec.Files), ".mkv")))
	case domain.KindSeries:
		folder := filepath.Join(parent, namer.SeriesFolder(meta))
		season := max(meta.Season, 1)
		ep := domain.EpisodeRef{Season: season, Episode: 1}
		writePreview(b, "folder", folder)
		writePreview(b, "file", filepath.Join(folder, namer.SeasonFolder(season),
			namer.SeriesFile(meta, ep, ".mkv")))
	}
}

func (s *EditScreen) confirmView() string {
	target := ""
	if s.list.Index() < len(s.records) {
		target = s.records[s.list.Index()].Meta.Title
	}
	dialog := panelStyle.Render(
		errStyle.Render("Delete links?") + "\n" +
			fmt.Sprintf("%s\nAll hardlinks of %q will be removed.\n", dimStyle.Render(target), target) +
			helpStyle.Render("y: delete · any key: cancel"),
	)
	return lipgloss.Place(s.width, max(s.height, 6), lipgloss.Center, lipgloss.Center, dialog)
}
