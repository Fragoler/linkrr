// Command linkrr is a fullscreen TUI manager that hardlinks qBittorrent
// downloads into Jellyfin-friendly library folders.
package main

import (
	"flag"
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/fragoler/linkrr/internal/config"
	"github.com/fragoler/linkrr/internal/library"
	"github.com/fragoler/linkrr/internal/naming"
	"github.com/fragoler/linkrr/internal/parser"
	"github.com/fragoler/linkrr/internal/scanner"
	"github.com/fragoler/linkrr/internal/store"
	"github.com/fragoler/linkrr/internal/tui"
)

// version is overridden at build time via -ldflags "-X main.version=...".
var version = "dev"

func main() {
	var (
		showVersion bool
		configDir   string
	)
	flag.BoolVar(&showVersion, "version", false, "print version and exit")
	flag.StringVar(&configDir, "config", "", "state directory (defaults to the OS config dir)")
	flag.Parse()

	if showVersion {
		fmt.Println("linkrr", version)
		return
	}

	if err := run(configDir); err != nil {
		fmt.Fprintln(os.Stderr, "linkrr:", err)
		os.Exit(1)
	}
}

// run is the composition root: it wires every concrete implementation
// behind the service's interfaces and starts the TUI.
func run(configDir string) error {
	cfg, err := config.Resolve(configDir)
	if err != nil {
		return fmt.Errorf("resolve config: %w", err)
	}
	st, err := store.New(cfg.Dir)
	if err != nil {
		return err
	}

	// store.Store implements both repository interfaces; linkrr keeps a
	// single state directory for all of its persistence needs.
	var _ library.MappingRepo = st
	var _ library.LinkRepo = st

	releaseParser := parser.New()
	svc := library.NewService(
		scanner.New(releaseParser),
		naming.NewJellyfin(),
		releaseParser,
		st, // mappings
		st, // link records
		library.NewLinker(),
	)

	program := tea.NewProgram(tui.New(svc), tea.WithAltScreen(), tea.WithMouseCellMotion())
	_, err = program.Run()
	return err
}
