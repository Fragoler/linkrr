package library

import (
	"io/fs"
	"os"
	"path/filepath"
)

// collectTargetStats walks root and stats every regular file, producing
// the candidate pool for hardlink (same-inode) detection. A missing root
// yields an empty pool.
func collectTargetStats(root string) []os.FileInfo {
	var out []os.FileInfo
	_ = filepath.WalkDir(root, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return nil
		}
		if info, err := d.Info(); err == nil {
			out = append(out, info)
		}
		return nil
	})
	return out
}

// sameFileAnywhere reports whether src shares an inode with any of the
// candidate stats, i.e. a hardlink of src already exists in the target
// tree.
func sameFileAnywhere(srcPath string, candidates []os.FileInfo) bool {
	src, err := os.Stat(srcPath)
	if err != nil {
		return false
	}
	for _, c := range candidates {
		if os.SameFile(src, c) {
			return true
		}
	}
	return false
}
