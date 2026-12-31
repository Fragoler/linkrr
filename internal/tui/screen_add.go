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

// paneLayout splits the total width between the master list and the
// detail pane. Returned values are inner widths (padding included,
// borders excluded), separated by a one-column gap.
func paneLayout(total int) (left, right int) {
	left = total / 3
	if left > 44 {
		left = 44
	}
	if left < 22 {
		left = 22
	}
	right = total - left - 5 // two borders per pane + one gap column
	if right < 22 {
		right = 22
		left = total - right - 5
	}
	if left < 0 {
		left = 0
	}
	if right < 0 {
		right = 0
	}
	return left, right
}

// AddScreen is a master–detail screen: pending downloads as a vertical
// card column on the left, the full metadata editor in a big card on the
// right. Enter moves focus into the right card — no modal is opened.
type AddScreen struct {
	ctx      *uiContext
	list     list.Model
	items    []domain.ScannedItem
	mappings []domain.CategoryMapping
	detail   *metaForm // editor bound to the item at index shown
	shown    int       // index currently rendered in the detail pane
	editing  bool      // the detail card owns the keyboard
	busy     bool
	width    int
	height   int
	leftW    int // inner width of the list card
	rightW   int // inner width of the detail card
	paneH    int // inner height of both cards
}

func newAddScreen(ctx *uiContext) *AddScreen {
	l := list.New([]list.Item{}, list.NewDefaultDelegate(), 40, 20)
	l.Title = "Pending downloads"
	l.SetShowStatusBar(true)
	l.SetFilteringEnabled(true)
	l.SetShowHelp(false)
	l.Styles.NoItems = dimStyle
	return &AddScreen{ctx: ctx, list: l, shown: -1}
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
	s.leftW, s.rightW = paneLayout(w)
	// Head and help rows sit above/below the cards; card borders add 2.
	s.paneH = max(h-4, 4)
	s.list.SetSize(max(s.leftW-2, 10), max(s.paneH-2, 4))
}

func (s *AddScreen) Capturing() bool { return s.editing }

// syncDetail rebuilds the right card for the currently selected list
// entry (unless it is already shown).
func (s *AddScreen) syncDetail() {
	if ix := s.list.Index(); ix >= 0 && ix < len(s.items) {
		if ix != s.shown || s.detail == nil {
			s.detail = newMetaForm(s.items[ix].Meta, s.mappings, true)
			s.shown = ix
		}
		return
	}
	s.detail, s.shown = nil, -1
}

func (s *AddScreen) Update(msg tea.Msg) (screen, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		s.SetSize(msg.Width, msg.Height)
		return s, nil

	case itemsLoadedMsg:
		s.busy = false
		s.editing = false
		s.mappings = msg.mappings
		if msg.err != nil {
			return s, s.ctx.flash("scan failed: "+msg.err.Error(), true)
		}
		s.items = msg.items
		s.refreshList()
		s.shown = -1 // the collection changed; always rebuild the card
		s.syncDetail()
		return s, nil

	case linkDoneMsg:
		s.busy = false
		s.editing = false
		if msg.err != nil {
			return s, s.ctx.flash("link failed: "+msg.err.Error(), true)
		}
		return s, tea.Batch(
			s.ctx.flash("linked → "+msg.item.Display(), false),
			s.loadItems(),
		)

	case mappingsSavedMsg:
		// New mappings change what Pending() reports; refresh silently.
		return s, s.loadItems()

	case tea.KeyMsg:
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
		if s.busy {
			return s, nil
		}
		switch msg.String() {
		case "r":
			s.busy = true
			return s, s.loadItems()
		case "enter":
			s.syncDetail()
			if s.detail == nil {
				return s, s.ctx.flash("nothing selected", true)
			}
			s.editing = true
			return s, s.detail.Focus()
		}
	}

	var cmd tea.Cmd
	s.list, cmd = s.list.Update(msg)
	// Master–detail: navigation updates the right card live.
	if !s.editing && s.list.Index() != s.shown {
		s.syncDetail()
	}
	return s, cmd
}

func (s *AddScreen) refreshList() {
	items := make([]list.Item, 0, len(s.items))
	for _, it := range s.items {
		items = append(items, pendingItem{it})
	}
	_ = s.list.SetItems(items)
}

func (s *AddScreen) submit() tea.Cmd {
	if s.detail == nil || s.shown < 0 || s.shown >= len(s.items) {
		return nil
	}
	item := s.items[s.shown]
	mapping, ok := s.detail.Mapping()
	if !ok {
		return s.ctx.flash("select a library mapping", true)
	}
	meta := s.detail.Meta()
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
	head := titleStyle.Render("Add new content") + "  " +
		dimStyle.Render(fmt.Sprintf("%d pending · %d libraries", len(s.items), len(s.mappings)))

	left := panelStyle.Width(s.leftW).Height(s.paneH).Render(s.list.View())
	right := s.detailView()
	body := lipgloss.JoinHorizontal(lipgloss.Top, left, " ", right)

	help := helpStyle.Render("enter: edit in the right card · r: rescan · /: filter")
	if s.editing {
		help = helpStyle.Render("tab/↑↓: field · ←→: change choice · ctrl+s: link · esc: back to list")
	}
	return lipgloss.JoinVertical(lipgloss.Left, head, body, help)
}

// detailView renders the big right-hand metadata card.
func (s *AddScreen) detailView() string {
	if s.detail == nil || s.shown < 0 || s.shown >= len(s.items) {
		return panelStyle.Width(s.rightW).Height(s.paneH).
			Render(dimStyle.Render("\nSelect a download on the left\nand press Enter to edit its metadata."))
	}
	item := s.items[s.shown]

	var b strings.Builder
	b.WriteString(previewHeaderStyle.Render("Metadata"))
	b.WriteString("\n\n")
	b.WriteString(s.detail.View())

	b.WriteString("\n\n")
	b.WriteString(previewHeaderStyle.Render("Source"))
	b.WriteString("\n")
	writeInfo(&b, "dir", item.SourceDir)
	writeInfo(&b, "group", item.Meta.Group)
	writeInfo(&b, "files", fmt.Sprintf("%d video file(s)", len(item.Files)))
	if item.Meta.Kind == domain.KindSeries {
		writeInfo(&b, "episodes", episodeSummary(item.Files))
	}

	b.WriteString("\n")
	b.WriteString(previewHeaderStyle.Render("Destination preview"))
	b.WriteString("\n")
	s.writeDestPreview(&b, item)

	style := panelStyle
	if s.editing {
		style = focusedPanelStyle
	}
	return style.Width(s.rightW).Height(s.paneH).Render(b.String())
}

// writeDestPreview renders the paths the naming engine would produce.
func (s *AddScreen) writeDestPreview(b *strings.Builder, item domain.ScannedItem) {
	mapping, ok := s.detail.Mapping()
	if !ok {
		b.WriteString(errStyle.Render("no library selected"))
		return
	}
	meta := s.detail.Meta()
	namer := s.ctx.namer
	switch meta.Kind {
	case domain.KindMovie:
		folder := filepath.Join(mapping.Target, namer.MovieFolder(meta))
		file := filepath.Join(folder, namer.MovieFile(meta, 0, len(item.Files), guessExt(item)))
		writePreview(b, "folder", folder)
		writePreview(b, "file", file)
	case domain.KindSeries:
		folder := filepath.Join(mapping.Target, namer.SeriesFolder(meta))
		season := max(meta.Season, 1)
		ep := domain.EpisodeRef{Season: season, Episode: 1}
		if len(item.Files) > 0 && item.Files[0].Episode > 0 {
			ep.Episode = item.Files[0].Episode
		}
		seasonDir := filepath.Join(folder, namer.SeasonFolder(season))
		file := filepath.Join(seasonDir, namer.SeriesFile(meta, ep, guessExt(item)))
		writePreview(b, "folder", folder)
		writePreview(b, "file", file)
	}
}

func writeInfo(b *strings.Builder, label, value string) {
	if strings.TrimSpace(value) == "" {
		return
	}
	b.WriteString(dimStyle.Render(label + ": "))
	b.WriteString(value)
	b.WriteString("\n")
}

// episodeSummary renders a compact episode range for the detail card.
func episodeSummary(files []domain.EpisodeRef) string {
	if len(files) == 0 {
		return "unknown"
	}
	if len(files) == 1 {
		return files[0].Label()
	}
	return fmt.Sprintf("%d files (%s … %s)", len(files), files[0].Label(), files[len(files)-1].Label())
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
