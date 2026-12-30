// Package store implements JSON-file persistence for linkrr state
// (category mappings and link records) inside a single state directory.
package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/fragoler/linkrr/internal/domain"
)

// Store persists mappings and link records as JSON documents in a state
// directory. All writes are atomic (temp file + rename) and serialized.
type Store struct {
	dir string
	mu  sync.Mutex
}

// New creates the state directory if needed.
func New(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create state dir %s: %w", dir, err)
	}
	return &Store{dir: dir}, nil
}

func (s *Store) mappingsPath() string { return filepath.Join(s.dir, "mappings.json") }
func (s *Store) linksPath() string    { return filepath.Join(s.dir, "links.json") }

// LoadMappings implements library.MappingRepo.
func (s *Store) LoadMappings() ([]domain.CategoryMapping, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return readJSON[[]domain.CategoryMapping](s.mappingsPath())
}

// SaveMappings implements library.MappingRepo.
func (s *Store) SaveMappings(mappings []domain.CategoryMapping) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return writeJSON(s.mappingsPath(), mappings)
}

// LoadLinks implements library.LinkRepo.
func (s *Store) LoadLinks() ([]domain.LinkRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return readJSON[[]domain.LinkRecord](s.linksPath())
}

// SaveLinks implements library.LinkRepo.
func (s *Store) SaveLinks(links []domain.LinkRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return writeJSON(s.linksPath(), links)
}

// readJSON decodes a JSON document; a missing file yields the zero value.
func readJSON[T any](path string) (T, error) {
	var out T
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return out, nil
		}
		return out, fmt.Errorf("read %s: %w", path, err)
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return out, fmt.Errorf("parse %s: %w", path, err)
	}
	return out, nil
}

// writeJSON atomically replaces the document at path.
func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal %s: %w", path, err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o644); err != nil {
		return fmt.Errorf("write %s: %w", tmp, err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("replace %s: %w", path, err)
	}
	return nil
}
