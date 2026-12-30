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

// EditScreen lists existing links and lets the user retitle or undo them.
type EditScreen struct {
	ctx        *uiContext
	list       list.Model
	records    []domain.LinkRecord
	form       *metaForm
	editIx     int
	inForm     bool
	confirming bool
	width      int
	height     int
}

func newEditScreen(ctx *uiContext) *EditScreen {
	l := list.New([]list.Item{}, list.NewDefaultDelegate(), 40, 20)
	l.Title = "Linked content"
	l.SetShowStatusBar(true)
	l.SetFilteringEnabled(true)
	l.SetShowHelp(false)
	l.Styles.NoItems = dimStyle
	return &EditScreen{ctx: ctx, list: l, editIx: -1}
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
	s.list.SetSize(max(w-4, 20), max(h-6, 6))
}

func (s *EditScreen) Capturing() bool { return s.inForm || s.confirming }

func (s *EditScreen) Update(msg tea.Msg) (screen, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		s.SetSize(msg.Width, msg.Height)
		return s, nil

	case recordsLoadedMsg:
		if msg.err != nil {
			return s, s.ctx.flash("load failed: "+msg.err.Error(), true)
		}
		s.records = msg.records
		s.refreshList()
		return s, nil

	case updateDoneMsg:
		s.inForm = false
		s.form = nil
		s.editIx = -1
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
		if s.inForm && s.form != nil {
			if msg.String() == "esc" {
				s.inForm = false
				s.form = nil
				s.editIx = -1
				return s, nil
			}
			if msg.String() == "ctrl+s" {
				return s, s.submit()
			}
			return s, s.form.Update(msg)
		}
		switch msg.String() {
		case "r":
			return s, s.loadRecords()
		case "e", "enter":
			return s.openForm()
		case "d":
			if s.list.Index() < len(s.records) {
				s.confirming = true
			}
			return s, nil
		}
	}

	var cmd tea.Cmd
	s.list, cmd = s.list.Update(msg)
	return s, cmd
}

func (s *EditScreen) refreshList() {
	items := make([]list.Item, 0, len(s.records))
	for _, rec := range s.records {
		items = append(items, recordItem{rec})
	}
	_ = s.list.SetItems(items)
}

func (s *EditScreen) openForm() (screen, tea.Cmd) {
	if s.list.Index() >= len(s.records) {
		return s, nil
	}
	s.editIx = s.list.Index()
	s.form = newMetaForm(s.records[s.editIx].Meta, nil, false)
	s.inForm = true
	return s, nil
}

func (s *EditScreen) submit() tea.Cmd {
	if s.editIx < 0 || s.editIx >= len(s.records) {
		return nil
	}
	rec := s.records[s.editIx]
	meta := s.form.Meta()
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
	if s.inForm && s.form != nil {
		return s.formView()
	}
	if s.confirming {
		return s.confirmView()
	}
	head := titleStyle.Render("Existing links") + "  " +
		dimStyle.Render(fmt.Sprintf("%d records", len(s.records)))
	body := panelStyle.Render(s.list.View())
	help := helpStyle.Render("enter/e: rename · d: delete links · r: refresh · /: filter")
	return lipgloss.JoinVertical(lipgloss.Left, head, body, help)
}

func (s *EditScreen) formView() string {
	rec := s.records[min(s.editIx, len(s.records)-1)]
	head := titleStyle.Render("Rename: " + rec.Meta.Title)
	fields := panelStyle.Render(s.form.View())
	preview := panelStyle.Render(s.previewView(rec))
	var content string
	if s.width >= 110 {
		content = lipgloss.JoinHorizontal(lipgloss.Top, fields, preview)
	} else {
		content = lipgloss.JoinVertical(lipgloss.Left, fields, preview)
	}
	help := helpStyle.Render("tab/↑↓: field · ctrl+s: apply rename · esc: cancel")
	return lipgloss.JoinVertical(lipgloss.Left, head, content, help)
}

// previewView shows where the record would live after the rename.
func (s *EditScreen) previewView(rec domain.LinkRecord) string {
	var b strings.Builder
	b.WriteString(previewHeaderStyle.Render("Renamed destination"))
	b.WriteString("\n")
	meta := s.form.Meta()
	namer := s.ctx.namer
	parent := filepath.Dir(rec.TargetDir)
	switch rec.Kind {
	case domain.KindMovie:
		writePreview(&b, "folder", filepath.Join(parent, namer.MovieFolder(meta)))
		writePreview(&b, "file", filepath.Join(parent, namer.MovieFolder(meta),
			namer.MovieFile(meta, 0, 1, ".mkv")))
	case domain.KindSeries:
		folder := filepath.Join(parent, namer.SeriesFolder(meta))
		ep := domain.EpisodeRef{Season: max(meta.Season, 1), Episode: 1}
		writePreview(&b, "folder", folder)
		writePreview(&b, "file", filepath.Join(folder, namer.SeasonFolder(ep.Season),
			namer.SeriesFile(meta, ep, ".mkv")))
	}
	b.WriteString(dimStyle.Render("hardlinks are renamed in place; sources stay untouched"))
	return b.String()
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
