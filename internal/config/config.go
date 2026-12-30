// Package config resolves where linkrr keeps its state directory.
package config

import (
	"os"
	"path/filepath"
)

// Config points at the directory holding mappings.json and links.json.
type Config struct {
	Dir string
}

// Resolve builds the configuration. Precedence: explicit flag value,
// LINKRR_CONFIG_DIR environment variable, then the OS config directory
// ($XDG_CONFIG_HOME/linkrr on Linux, %AppData%/linkrr on Windows).
func Resolve(explicit string) (Config, error) {
	dir := explicit
	if dir == "" {
		dir = os.Getenv("LINKRR_CONFIG_DIR")
	}
	if dir == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			// No OS config dir (bare container/home setups): fall back to
			// ~/.config/linkrr like the XDG default.
			home, herr := os.UserHomeDir()
			if herr != nil {
				return Config{}, herr
			}
			base = filepath.Join(home, ".config")
		}
		dir = filepath.Join(base, "linkrr")
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return Config{}, err
	}
	return Config{Dir: abs}, nil
}
