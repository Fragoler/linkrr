package tui

import "github.com/fragoler/linkrr/internal/domain"

// flashMsg shows a short-lived status line message.
type flashMsg struct {
	text  string
	isErr bool
}

// clearFlashMsg removes an expired flash message.
type clearFlashMsg struct{ seq int }

// Domain messages, each owned by exactly one screen.

type itemsLoadedMsg struct {
	items    []domain.ScannedItem
	mappings []domain.CategoryMapping
	err      error
}

type recordsLoadedMsg struct {
	records []domain.LinkRecord
	err     error
}

type mappingsLoadedMsg struct {
	mappings []domain.CategoryMapping
	err      error
}

type mappingsSavedMsg struct{ err error }

type linkDoneMsg struct {
	item domain.ScannedItem
	err  error
}

type updateDoneMsg struct{ err error }

type deleteDoneMsg struct{ err error }
