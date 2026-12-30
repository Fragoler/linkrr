// Package library implements the linking pipeline: it turns scanned
// qBittorrent items into hardlinked Jellyfin library folders and keeps the
// resulting records up to date. It depends only on the interfaces defined
// here plus domain/naming/parser types, so every collaborator can be
// replaced in tests.
package library

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
)

// Linker is the minimal set of filesystem operations needed to materialize
// hardlinks and rearrange them. It exists so the service can be tested
// against a fake and so OS quirks live in exactly one place.
type Linker interface {
	// MkdirAll creates dir and any missing parents.
	MkdirAll(dir string) error
	// Link creates a hardlink at dst pointing at the same inode as src.
	Link(src, dst string) error
	// Unlink removes a hardlink. It must not follow the link or delete
	// the source.
	Unlink(path string) error
	// Rename moves or renames a linked file (links survive a rename).
	Rename(oldPath, newPath string) error
	// SameFile reports whether both paths point at the same inode.
	SameFile(a, b string) (bool, error)
	// PruneEmptyDirs removes empty directories from start upward, never
	// touching stop itself.
	PruneEmptyDirs(start, stop string) error
}

// osLinker is the standard-library implementation of Linker.
type osLinker struct{}

// NewLinker returns the real filesystem linker.
func NewLinker() Linker { return osLinker{} }

func (osLinker) MkdirAll(dir string) error {
	return os.MkdirAll(dir, 0o755)
}

func (osLinker) Link(src, dst string) error {
	if err := os.Link(src, dst); err != nil {
		if isCrossDevice(err) {
			return fmt.Errorf("%w: cannot hardlink across filesystems — source and target must live on the same drive", err)
		}
		return err
	}
	return nil
}

func (osLinker) Unlink(path string) error {
	return os.Remove(path)
}

func (osLinker) Rename(oldPath, newPath string) error {
	return os.Rename(oldPath, newPath)
}

func (osLinker) SameFile(a, b string) (bool, error) {
	sa, err := os.Stat(a)
	if err != nil {
		return false, err
	}
	sb, err := os.Stat(b)
	if err != nil {
		return false, err
	}
	return os.SameFile(sa, sb), nil
}

func (osLinker) PruneEmptyDirs(start, stop string) error {
	cur := start
	for cur != stop && cur != "" && cur != "." && cur != string(filepath.Separator) {
		entries, err := os.ReadDir(cur)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				// Already gone (e.g. a parent was pruned first); keep
				// climbing towards stop.
				cur = filepath.Dir(cur)
				continue
			}
			return err
		}
		if len(entries) > 0 {
			return nil
		}
		if err := os.Remove(cur); err != nil {
			return err
		}
		cur = filepath.Dir(cur)
	}
	return nil
}

// isCrossDevice recognizes the "different filesystem" errno on every
// supported platform: EXDEV (18) on Unix, ERROR_NOT_SAME_DEVICE (17) on
// Windows.
func isCrossDevice(err error) bool {
	var errno syscall.Errno
	if errors.As(err, &errno) {
		if runtime.GOOS == "windows" {
			return errno == 17
		}
		return errno == 18
	}
	return false
}
