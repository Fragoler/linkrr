package tui

import (
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/fragoler/linkrr/internal/domain"
)

// formField is one editable row of a form: either a text input or a
// cycling choice (‹ value ›).
type formField struct {
	label    string
	input    textinput.Model
	choices  []string
	choiceIx int
	isChoice bool
}

func newTextField(label, value, placeholder string, limit, width int) formField {
	ti := textinput.New()
	ti.Prompt = ""
	ti.Placeholder = placeholder
	ti.CharLimit = limit
	ti.Width = width
	ti.SetValue(value)
	return formField{label: label, input: ti}
}

func newChoiceField(label string, choices []string, selected int) formField {
	if len(choices) == 0 {
		choices = []string{"—"}
		selected = 0
	}
	return formField{label: label, choices: choices, choiceIx: selected, isChoice: true}
}

func (f *formField) value() string {
	if f.isChoice {
		if f.choiceIx < len(f.choices) {
			return f.choices[f.choiceIx]
		}
		return ""
	}
	return f.input.Value()
}

func (f *formField) cycle(delta int) {
	if len(f.choices) == 0 {
		return
	}
	f.choiceIx = (f.choiceIx + delta + len(f.choices)) % len(f.choices)
}

// form is a stack of fields with cursor navigation shared by all screens.
type form struct {
	fields []formField
	cursor int
}

// Update routes navigation and editing keys to the focused field.
func (f *form) Update(msg tea.Msg) tea.Cmd {
	if key, ok := msg.(tea.KeyMsg); ok {
		switch key.String() {
		case "tab", "down", "enter":
			return f.focus((f.cursor + 1) % len(f.fields))
		case "shift+tab", "up":
			return f.focus((f.cursor - 1 + len(f.fields)) % len(f.fields))
		}
		cur := &f.fields[f.cursor]
		if cur.isChoice {
			switch key.String() {
			case "left", "h":
				cur.cycle(-1)
			case "right", "l":
				cur.cycle(1)
			}
			return nil
		}
	}
	var cmd tea.Cmd
	f.fields[f.cursor].input, cmd = f.fields[f.cursor].input.Update(msg)
	return cmd
}

// focus blurs every field and focuses the one at index i.
func (f *form) focus(i int) tea.Cmd {
	var cmd tea.Cmd
	for j := range f.fields {
		f.fields[j].input.Blur()
	}
	f.cursor = i
	if !f.fields[i].isChoice {
		cmd = f.fields[i].input.Focus()
	}
	return cmd
}

func (f *form) View() string {
	rows := make([]string, 0, len(f.fields))
	for i := range f.fields {
		fld := &f.fields[i]
		lbl := labelStyle.Render(fld.label)
		if i == f.cursor {
			lbl = focusedLabelStyle.Render(fld.label)
		}
		var val string
		if fld.isChoice {
			val = dimStyle.Render("‹ ") + choiceStyle.Render(fld.value()) + dimStyle.Render(" ›")
		} else {
			val = fld.input.View()
		}
		rows = append(rows, lipgloss.JoinHorizontal(lipgloss.Top, lbl, val))
	}
	return lipgloss.JoinVertical(lipgloss.Left, rows...)
}

// metaForm edits domain.Meta values, optionally including the library
// (category mapping) choice used by the Add screen.
type metaForm struct {
	form           form
	mappings       []domain.CategoryMapping
	includeMapping bool
}

func newMetaForm(meta domain.Meta, mappings []domain.CategoryMapping, includeMapping bool) *metaForm {
	kindIx := 1 // default to series for episodic guesses
	if meta.Kind == domain.KindMovie {
		kindIx = 0
	}
	fields := []formField{
		newTextField("Title", meta.Title, "Release title", 80, 48),
		newTextField("Year", itoa(meta.Year), "2023", 4, 8),
		newTextField("Quality", meta.Quality, "1080p", 16, 12),
		newTextField("Codec", meta.Codec, "x265", 16, 12),
		newTextField("Edition", meta.Edition, "Extended", 24, 20),
		newTextField("Season", itoa(meta.Season), "1", 3, 6),
		newChoiceField("Kind", []string{domain.KindMovie.Label(), domain.KindSeries.Label()}, kindIx),
	}
	f := &metaForm{includeMapping: includeMapping, mappings: mappings}
	if includeMapping {
		fields = append(fields, newChoiceField("Library", mappingChoices(mappings), 0))
	}
	f.form = form{fields: fields, cursor: 0}
	f.form.focus(0)
	return f
}

// Update and View delegate to the underlying field stack.
func (m *metaForm) Update(msg tea.Msg) tea.Cmd { return m.form.Update(msg) }

func (m *metaForm) View() string { return m.form.View() }

// Focus moves the cursor to the first field, for entering edit mode.
func (m *metaForm) Focus() tea.Cmd { return m.form.focus(0) }

// Meta parses the field values into a domain.Meta.
func (m *metaForm) Meta() domain.Meta {
	get := func(label string) string {
		for i := range m.form.fields {
			if m.form.fields[i].label == label {
				return m.form.fields[i].value()
			}
		}
		return ""
	}
	kind := domain.KindSeries
	if get("Kind") == domain.KindMovie.Label() {
		kind = domain.KindMovie
	}
	return domain.Meta{
		Title:   strings.TrimSpace(get("Title")),
		Year:    atoiSafe(get("Year")),
		Quality: strings.TrimSpace(get("Quality")),
		Codec:   strings.TrimSpace(get("Codec")),
		Edition: strings.TrimSpace(get("Edition")),
		Season:  atoiSafe(get("Season")),
		Kind:    kind,
	}
}

// Mapping returns the selected category mapping, if the form has one.
func (m *metaForm) Mapping() (domain.CategoryMapping, bool) {
	if !m.includeMapping || len(m.mappings) == 0 {
		return domain.CategoryMapping{}, false
	}
	for i := range m.form.fields {
		if m.form.fields[i].label == "Library" {
			if ix := m.form.fields[i].choiceIx; ix < len(m.mappings) {
				return m.mappings[ix], true
			}
		}
	}
	return domain.CategoryMapping{}, false
}

// mappingChoices renders selectable labels for the library field.
func mappingChoices(mappings []domain.CategoryMapping) []string {
	choices := make([]string, 0, len(mappings))
	for _, m := range mappings {
		choices = append(choices, m.Category+" → "+m.Target)
	}
	return choices
}

// mappingForm edits a single category mapping. Index is the position of
// the mapping in the table, or -1 when creating a new one.
type mappingForm struct {
	form  form
	index int
}

func newMappingForm(m domain.CategoryMapping, index int) *mappingForm {
	kindIx := 1
	if m.Kind == domain.KindMovie {
		kindIx = 0
	}
	f := &mappingForm{index: index}
	f.form = form{
		fields: []formField{
			newTextField("Category", m.Category, "qbittorrent category label", 60, 32),
			newTextField("Source", m.Source, "/downloads/movies", 120, 48),
			newTextField("Target", m.Target, "/media/movies", 120, 48),
			newChoiceField("Kind", []string{domain.KindMovie.Label(), domain.KindSeries.Label()}, kindIx),
		},
		cursor: 0,
	}
	f.form.focus(0)
	return f
}

// Update and View delegate to the underlying field stack.
func (m *mappingForm) Update(msg tea.Msg) tea.Cmd { return m.form.Update(msg) }

func (m *mappingForm) View() string { return m.form.View() }

// Mapping parses the form into a category mapping.
func (m *mappingForm) Mapping() domain.CategoryMapping {
	get := func(label string) string {
		for i := range m.form.fields {
			if m.form.fields[i].label == label {
				return m.form.fields[i].value()
			}
		}
		return ""
	}
	kind := domain.KindSeries
	if get("Kind") == domain.KindMovie.Label() {
		kind = domain.KindMovie
	}
	return domain.CategoryMapping{
		Category: strings.TrimSpace(get("Category")),
		Source:   strings.TrimSpace(get("Source")),
		Target:   strings.TrimSpace(get("Target")),
		Kind:     kind,
	}
}

// Index reports which table row is being edited (-1 for a new mapping).
func (m *mappingForm) Index() int { return m.index }

func itoa(v int) string {
	if v <= 0 {
		return ""
	}
	return strconv.Itoa(v)
}

func atoiSafe(s string) int {
	v, _ := strconv.Atoi(strings.TrimSpace(s))
	return v
}
