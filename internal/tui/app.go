package tui

import (
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/fragoler/linkrr/internal/library"
	"github.com/fragoler/linkrr/internal/naming"
)

// ScreenID identifies the three application screens.
type ScreenID int

const (
	ScreenAdd ScreenID = iota
	ScreenEdit
	ScreenMapping
)

// screen is the contract every application screen fulfils. The root model
// routes input to the active screen and domain messages to their owners.
type screen interface {
	id() ScreenID
	Init() tea.Cmd
	Update(tea.Msg) (screen, tea.Cmd)
	View() string
	// Capturing reports whether the screen owns the keyboard right now
	// (a form or dialog is open), which suppresses global keys.
	Capturing() bool
}

// uiContext bundles everything screens share: the domain service, the
// naming engine for previews and the status-line callback.
type uiContext struct {
	svc   *library.Service
	namer naming.Namer
	flash func(text string, isErr bool) tea.Cmd
}

// App is the root bubbletea model: tabs, active screen and status line.
type App struct {
	width, height int
	active        ScreenID
	add           *AddScreen
	edit          *EditScreen
	mapping       *MappingScreen
	flashText     string
	flashIsErr    bool
	flashSeq      int
}

// New builds the application around the given service.
func New(svc *library.Service) *App {
	ctx := &uiContext{svc: svc, namer: svc.Namer()}
	a := &App{
		active:  ScreenAdd,
		add:     newAddScreen(ctx),
		edit:    newEditScreen(ctx),
		mapping: newMappingScreen(ctx),
	}
	ctx.flash = func(text string, isErr bool) tea.Cmd {
		a.flashText, a.flashIsErr = text, isErr
		a.flashSeq++
		seq := a.flashSeq
		return tea.Tick(5*time.Second, func(time.Time) tea.Msg { return clearFlashMsg{seq} })
	}
	return a
}

// Init triggers the initial data load of every screen.
func (a *App) Init() tea.Cmd {
	return tea.Batch(a.add.Init(), a.edit.Init(), a.mapping.Init())
}

func (a *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch m := msg.(type) {
	case tea.WindowSizeMsg:
		a.width, a.height = m.Width, m.Height
		// Screens get the full terminal minus the horizontal document
		// margin and the tab bar / footer rows, edge to edge.
		w, h := a.width-2, a.height-2
		a.add.SetSize(w, h)
		a.edit.SetSize(w, h)
		a.mapping.SetSize(w, h)
		return a, nil

	case tea.KeyMsg:
		if m.String() == "ctrl+c" {
			return a, tea.Quit
		}
		if !a.activeScreen().Capturing() {
			switch m.String() {
			case "alt+1":
				a.active = ScreenAdd
				return a, nil
			case "alt+2":
				a.active = ScreenEdit
				return a, nil
			case "alt+3":
				a.active = ScreenMapping
				return a, nil
			case "tab":
				a.active = (a.active + 1) % 3
				return a, nil
			case "shift+tab":
				a.active = (a.active + 2) % 3
				return a, nil
			}
		}

	case clearFlashMsg:
		if m.seq == a.flashSeq {
			a.flashText, a.flashIsErr = "", false
		}
		return a, nil
	}

	// Domain messages are routed to their owning screen regardless of
	// which screen is visible, so background loads are never lost.
	switch msg.(type) {
	case itemsLoadedMsg, linkDoneMsg, mappingsSavedMsg:
		sc, cmd := a.add.Update(msg)
		a.add = sc.(*AddScreen)
		return a, cmd
	case recordsLoadedMsg, updateDoneMsg, deleteDoneMsg:
		sc, cmd := a.edit.Update(msg)
		a.edit = sc.(*EditScreen)
		return a, cmd
	case mappingsLoadedMsg:
		sc, cmd := a.mapping.Update(msg)
		a.mapping = sc.(*MappingScreen)
		return a, cmd
	}

	sc, cmd := a.activeScreen().Update(msg)
	a.setActive(sc)
	return a, cmd
}

func (a *App) activeScreen() screen {
	switch a.active {
	case ScreenEdit:
		return a.edit
	case ScreenMapping:
		return a.mapping
	default:
		return a.add
	}
}

func (a *App) setActive(sc screen) {
	switch sc.id() {
	case ScreenEdit:
		a.edit = sc.(*EditScreen)
	case ScreenMapping:
		a.mapping = sc.(*MappingScreen)
	default:
		a.add = sc.(*AddScreen)
	}
}

func (a *App) View() string {
	content := lipgloss.JoinVertical(lipgloss.Left,
		a.tabsView(),
		a.activeScreen().View(),
		a.footerView(),
	)
	// Pin the content (and therefore the footer) to the very bottom of
	// the terminal, filling every row.
	return docStyle.Render(
		lipgloss.NewStyle().Height(a.height).MaxHeight(a.height).Render(content),
	)
}

func (a *App) tabsView() string {
	tabs := []string{" alt+1 · Add new ", " alt+2 · Existing ", " alt+3 · Mappings "}
	var b []string
	for i, t := range tabs {
		if ScreenID(i) == a.active {
			b = append(b, activeTabStyle.Render(t))
		} else {
			b = append(b, tabStyle.Render(t))
		}
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, b...)
}

func (a *App) footerView() string {
	if a.flashText != "" {
		if a.flashIsErr {
			return errStyle.Render("✗ " + a.flashText)
		}
		return okStyle.Render("✓ " + a.flashText)
	}
	return helpStyle.Render("tab / shift+tab: switch screen · alt+1..3: jump to screen · ctrl+c: quit")
}
