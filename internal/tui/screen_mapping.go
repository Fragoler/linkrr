package tui

import (
	"fmt"

	"github.com/charmbracelet/bubbles/table"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/fragoler/linkrr/internal/domain"
)

// MappingScreen configures the qBittorrent category → Jellyfin library
// wiring persisted through the service.
type MappingScreen struct {
	ctx        *uiContext
	table      table.Model
	mappings   []domain.CategoryMapping
	form       *mappingForm
	inForm     bool
	confirming bool
	width      int
	height     int
}

func newMappingScreen(ctx *uiContext) *MappingScreen {
	cols := []table.Column{
		{Title: "Category", Width: 16},
		{Title: "Source (qBittorrent)", Width: 34},
		{Title: "Target (Jellyfin)", Width: 34},
		{Title: "Kind", Width: 8},
	}
	t := table.New(
		table.WithColumns(cols),
		table.WithRows(nil),
		table.WithFocused(true),
		table.WithHeight(10),
	)
	return &MappingScreen{ctx: ctx, table: t}
}

func (s *MappingScreen) id() ScreenID { return ScreenMapping }

func (s *MappingScreen) Init() tea.Cmd { return s.loadMappings() }

func (s *MappingScreen) loadMappings() tea.Cmd {
	return func() tea.Msg {
		mappings, err := s.ctx.svc.Mappings()
		return mappingsLoadedMsg{mappings: mappings, err: err}
	}
}

func (s *MappingScreen) SetSize(w, h int) {
	s.width, s.height = w, h
	s.table.SetWidth(max(w-4, 20))
	s.table.SetHeight(max(h-6, 6))
	cols := s.table.Columns()
	if len(cols) == 4 {
		rest := max(w-4, 20) - 12 - cols[0].Width - cols[3].Width
		half := max(rest/2, 16)
		cols[1].Width, cols[2].Width = half, half
		s.table.SetColumns(cols)
	}
}

func (s *MappingScreen) Capturing() bool { return s.inForm || s.confirming }

func (s *MappingScreen) Update(msg tea.Msg) (screen, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		s.SetSize(msg.Width, msg.Height)
		return s, nil

	case mappingsLoadedMsg:
		if msg.err != nil {
			return s, s.ctx.flash("load failed: "+msg.err.Error(), true)
		}
		s.mappings = msg.mappings
		s.refreshRows()
		return s, nil

	case mappingsSavedMsg:
		if msg.err != nil {
			return s, s.ctx.flash("save failed: "+msg.err.Error(), true)
		}
		return s, tea.Batch(s.ctx.flash("mappings saved ✓", false), s.loadMappings())

	case tea.KeyMsg:
		if s.confirming {
			if msg.String() == "y" || msg.String() == "Y" {
				return s, s.delete()
			}
			s.confirming = false
			return s, nil
		}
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
		switch msg.String() {
		case "a":
			s.form = newMappingForm(domain.CategoryMapping{Kind: domain.KindMovie}, -1)
			s.inForm = true
			return s, nil
		case "e", "enter":
			return s.editSelected()
		case "d":
			if s.table.Cursor() < len(s.mappings) {
				s.confirming = true
			}
			return s, nil
		}
	}

	var cmd tea.Cmd
	s.table, cmd = s.table.Update(msg)
	return s, cmd
}

func (s *MappingScreen) refreshRows() {
	rows := make([]table.Row, 0, len(s.mappings))
	for _, m := range s.mappings {
		rows = append(rows, table.Row{m.Category, m.Source, m.Target, m.Kind.Label()})
	}
	s.table.SetRows(rows)
}

func (s *MappingScreen) editSelected() (screen, tea.Cmd) {
	ix := s.table.Cursor()
	if ix >= len(s.mappings) {
		return s, nil
	}
	s.form = newMappingForm(s.mappings[ix], ix)
	s.inForm = true
	return s, nil
}

func (s *MappingScreen) submit() tea.Cmd {
	m := s.form.Mapping()
	if err := m.Validate(); err != nil {
		return s.ctx.flash(err.Error(), true)
	}
	updated := make([]domain.CategoryMapping, len(s.mappings))
	copy(updated, s.mappings)
	if s.form.Index() >= 0 && s.form.Index() < len(updated) {
		updated[s.form.Index()] = m
	} else {
		updated = append(updated, m)
	}
	return func() tea.Msg {
		return mappingsSavedMsg{err: s.ctx.svc.SaveMappings(updated)}
	}
}

func (s *MappingScreen) delete() tea.Cmd {
	ix := s.table.Cursor()
	if ix >= len(s.mappings) {
		return nil
	}
	updated := make([]domain.CategoryMapping, 0, len(s.mappings)-1)
	updated = append(updated, s.mappings[:ix]...)
	updated = append(updated, s.mappings[ix+1:]...)
	return func() tea.Msg {
		return mappingsSavedMsg{err: s.ctx.svc.SaveMappings(updated)}
	}
}

func (s *MappingScreen) View() string {
	if s.inForm && s.form != nil {
		head := titleStyle.Render("Mapping")
		body := panelStyle.Render(s.form.View())
		help := helpStyle.Render("tab/↑↓: field · ←→: change kind · ctrl+s: save · esc: cancel")
		return lipgloss.JoinVertical(lipgloss.Left, head, body, help)
	}
	if s.confirming {
		target := ""
		if s.table.Cursor() < len(s.mappings) {
			target = s.mappings[s.table.Cursor()].Category
		}
		dialog := panelStyle.Render(
			errStyle.Render("Delete mapping?") + "\n" +
				dimStyle.Render(target) + "\n" +
				helpStyle.Render("y: delete · any key: cancel"),
		)
		return lipgloss.Place(s.width, max(s.height, 6), lipgloss.Center, lipgloss.Center, dialog)
	}
	head := titleStyle.Render("Category mappings") + "  " +
		dimStyle.Render(fmt.Sprintf("%d mappings", len(s.mappings)))
	body := panelStyle.Render(s.table.View())
	help := helpStyle.Render("a: add · enter/e: edit · d: delete")
	return lipgloss.JoinVertical(lipgloss.Left, head, body, help)
}
