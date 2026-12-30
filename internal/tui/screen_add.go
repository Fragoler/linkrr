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

// pendingItem adapts a ScannedItem to the bubbles list widget.
type pendingItem struct{ item domain.ScannedItem }

func (p pendingItem) Title() string {
	meta := p.item.Meta
	title := p.item.Display()
	if meta.Year > 0 {
		title += fmt.Sprintf(" (%d)", meta.Year)
	}
	return title
}

func (p pendingItem) Description() string {
	parts := []string{p.item.Meta.Kind.Label()}
	if p.item.Meta.Quality != "" {
		parts = append(parts, p.item.Meta.Quality)
	}
	if p.item.Meta.Source != "" {
		parts = append(parts, p.item.Meta.Source)
	}
	if p.item.Meta.Kind == domain.KindSeries && len(p.item.Files) > 0 {
		parts = append(parts, fmt.Sprintf("%d episodes", len(p.item.Files)))
	}
	parts = append(parts, filepath.Base(p.item.SourceDir))
	return strings.Join(parts, " · ")
}

func (p pendingItem) FilterValue() string {
	return p.item.Display() + " " + filepath.Base(p.item.SourceDir)
}

// AddScreen shows unlinked qBittorrent downloads and drives the linking
// form.
type AddScreen struct {
	ctx      *uiContext
	list     list.Model
	items    []domain.ScannedItem
	mappings []domain.CategoryMapping
	form     *metaForm
	inForm   bool
	busy     bool
	width    int
	height   int
}

func newAddScreen(ctx *uiContext) *AddScreen {
	l := list.New([]list.Item{}, list.NewDefaultDelegate(), 40, 20)
	l.Title = "Pending downloads"
	l.SetShowStatusBar(true)
	l.SetFilteringEnabled(true)
	l.SetShowHelp(false)
	l.Styles.NoItems = dimStyle
	return &AddScreen{ctx: ctx, list: l}
}

func (s *AddScreen) id() ScreenID { return ScreenAdd }

func (s *AddScreen) Init() tea.Cmd { return s.loadItems() }

// loadItems rescans the collection asynchronously.
func (s *AddScreen) loadItems() tea.Cmd {
	return func() tea.Msg {
		items, err := s.ctx.svc.Pending()
		mappings, _ := s.ctx.svc.Mappings()
		return itemsLoadedMsg{items: items, mappings: mappings, err: err}
	}
}

func (s *AddScreen) SetSize(w, h int) {
	s.width, s.height = w, h
	s.list.SetSize(max(w-4, 20), max(h-6, 6))
}

func (s *AddScreen) Capturing() bool { return s.inForm }

func (s *AddScreen) Update(msg tea.Msg) (screen, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		s.SetSize(msg.Width, msg.Height)
		return s, nil

	case itemsLoadedMsg:
		s.busy = false
		s.mappings = msg.mappings
		if msg.err != nil {
			return s, s.ctx.flash("scan failed: "+msg.err.Error(), true)
		}
		s.items = msg.items
		s.refreshList()
		return s, nil

	case linkDoneMsg:
		s.busy = false
		if msg.err != nil {
			return s, s.ctx.flash("link failed: "+msg.err.Error(), true)
		}
		s.inForm = false
		s.form = nil
		return s, tea.Batch(
			s.ctx.flash("linked → "+msg.item.Display(), false),
			s.loadItems(),
		)

	case mappingsSavedMsg:
		// New mappings change what Pending() reports; refresh silently.
		return s, s.loadItems()

	case tea.KeyMsg:
		if s.inForm && s.form != nil {
			if msg.String() == "esc" {
				s.inForm = false
				s.form = nil
				return s, nil
			}
			if msg.String() == "ctrl+s" {
				return s, s.submit()
			}
			return s, s.form.Update(msg)
		}
		if s.busy {
			return s, nil
		}
		switch msg.String() {
		case "r":
			s.busy = true
			return s, s.loadItems()
		case "enter":
			return s.openForm()
		}
	}

	var cmd tea.Cmd
	s.list, cmd = s.list.Update(msg)
	return s, cmd
}

func (s *AddScreen) refreshList() {
	items := make([]list.Item, 0, len(s.items))
	for _, it := range s.items {
		items = append(items, pendingItem{it})
	}
	_ = s.list.SetItems(items)
}

func (s *AddScreen) openForm() (screen, tea.Cmd) {
	if s.list.Index() >= len(s.items) || len(s.mappings) == 0 {
		return s, s.ctx.flash("no category mappings yet — configure them on screen 3", true)
	}
	item := s.items[s.list.Index()]
	s.form = newMetaForm(item.Meta, s.mappings, true)
	s.inForm = true
	return s, nil
}

func (s *AddScreen) submit() tea.Cmd {
	if s.list.Index() >= len(s.items) {
		return nil
	}
	item := s.items[s.list.Index()]
	mapping, ok := s.form.Mapping()
	if !ok {
		return s.ctx.flash("select a library mapping", true)
	}
	meta := s.form.Meta()
	if meta.Title == "" {
		return s.ctx.flash("title must not be empty", true)
	}
	s.busy = true
	return func() tea.Msg {
		_, err := s.ctx.svc.Link(item, mapping, meta)
		return linkDoneMsg{item: item, err: err}
	}
}

func (s *AddScreen) View() string {
	if s.inForm && s.form != nil {
		return s.formView()
	}
	head := titleStyle.Render("Add new content") + "  " +
		dimStyle.Render(fmt.Sprintf("%d pending · %d libraries", len(s.items), len(s.mappings)))
	body := panelStyle.Render(s.list.View())
	help := helpStyle.Render("enter: link · r: rescan · /: filter · esc: clear filter")
	return lipgloss.JoinVertical(lipgloss.Left, head, body, help)
}

func (s *AddScreen) formView() string {
	item := s.items[min(s.list.Index(), len(s.items)-1)]
	fields := panelStyle.Render(s.form.View())
	preview := panelStyle.Render(s.previewView(item))
	var content string
	if s.width >= 110 {
		content = lipgloss.JoinHorizontal(lipgloss.Top, fields, preview)
	} else {
		content = lipgloss.JoinVertical(lipgloss.Left, fields, preview)
	}
	head := titleStyle.Render("Link: " + item.Display())
	help := helpStyle.Render("tab/↑↓: field · ←→: change choice · ctrl+s: link · esc: cancel")
	return lipgloss.JoinVertical(lipgloss.Left, head, content, help)
}

// previewView renders the destination paths the naming engine would
// produce for the current form values.
func (s *AddScreen) previewView(item domain.ScannedItem) string {
	var b strings.Builder
	b.WriteString(previewHeaderStyle.Render("Destination preview"))
	b.WriteString("\n")
	mapping, ok := s.form.Mapping()
	if !ok {
		b.WriteString(errStyle.Render("no library selected"))
		return b.String()
	}
	meta := s.form.Meta()
	namer := s.ctx.namer
	switch meta.Kind {
	case domain.KindMovie:
		folder := filepath.Join(mapping.Target, namer.MovieFolder(meta))
		file := filepath.Join(folder, namer.MovieFile(meta, 0, 1, guessExt(item)))
		writePreview(&b, "folder", folder)
		writePreview(&b, "file", file)
	case domain.KindSeries:
		folder := filepath.Join(mapping.Target, namer.SeriesFolder(meta))
		season := max(meta.Season, 1)
		ep := domain.EpisodeRef{Season: season, Episode: 1, EndEpisode: 1}
		if len(item.Files) > 0 && item.Files[0].Episode > 0 {
			ep.Episode = item.Files[0].Episode
		}
		seasonDir := filepath.Join(folder, namer.SeasonFolder(season))
		file := filepath.Join(seasonDir, namer.SeriesFile(meta, ep, guessExt(item)))
		writePreview(&b, "folder", folder)
		writePreview(&b, "file", file)
		b.WriteString(dimStyle.Render(fmt.Sprintf("episodes: %d", len(item.Files))))
	}
	return b.String()
}

func writePreview(b *strings.Builder, label, path string) {
	b.WriteString(dimStyle.Render(label + ": "))
	b.WriteString(okStyle.Render(path))
	b.WriteString("\n")
}

// guessExt picks the extension of the first source file for previews.
func guessExt(item domain.ScannedItem) string {
	if len(item.Files) == 0 {
		return ".mkv"
	}
	return filepath.Ext(item.Files[0].File)
}
