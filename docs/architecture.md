# Architecture

linkrr is a fullscreen TUI that turns qBittorrent download folders into a
Jellyfin-friendly library using hardlinks. Sources are never moved or
renamed; only hardlinks are created, renamed and removed.

## Package layout

```
cmd/linkrr        composition root: wiring + program start
internal/domain   pure entities: Meta, ScannedItem, CategoryMapping, LinkRecord
internal/parser   release-name parsing (title, year, quality, SxxEyy, ...)
internal/naming   Jellyfin naming conventions + filesystem sanitization
internal/scanner  discovers releases inside category directories
internal/library  linking pipeline (service) + Linker filesystem abstraction
internal/store    JSON persistence (atomic writes, single state dir)
internal/config   state-directory resolution (flag > env > OS default)
internal/tui      bubbletea application: root model + three screens
```

Dependencies point strictly inwards: `tui → library → {parser, naming,
scanner} → domain`. Nothing depends on `tui` or `store` except `main`,
which is the only place where concrete implementations are chosen.

## Design principles

- **Single responsibility** — every package answers exactly one question:
  how to read a release name (`parser`), how to spell a Jellyfin path
  (`naming`), where downloads live (`scanner`), how to touch the
  filesystem (`library.Linker`), how to persist state (`store`).
- **Dependency inversion** — `library.Service` is constructed from five
  interfaces declared next to it (`Scanner`, `Namer`, `MappingRepo`,
  `LinkRepo`, `Linker`). All of them are faked in `service_test.go`; the
  real filesystem code is tested separately against `t.TempDir()`.
- **Open/closed** — new naming schemes (Plex, plain files) or parsers are
  additions: implement `naming.Namer` / `parser.Parser` and swap the
  constructor in `main.go`. No existing package changes.
- **Liskov** — implementations are pure/leaf behaviors that honor their
  interface contracts (e.g. `Linker.Unlink` never deletes the source), so
  any substitute is safe wherever the interface is used.
- **Interface segregation** — repositories are two tiny interfaces
  (`MappingRepo`, `LinkRepo`) instead of one god-object `Storage`; the
  concrete `store.Store` happens to implement both.
- **Immutable domain data** — `domain` types carry no I/O, no clocks and
  no globals, which keeps the TUI preview logic (`naming` calls inside
  form render) side-effect free.

## Data flow

1. **Scan** — `scanner` walks each mapped category directory
   (`CategoryMapping.Source`), groups video files per release folder,
   and enriches them with `parser.Parse` / `parser.ParseFile` results
   (episode coordinates per file, metadata per release).
2. **Filter** — `library.Service.Pending` hides items that are already
   linked, either by a stored `LinkRecord` or — without any record — by
   same-inode detection: every file of the item must have a hardlink
   twin somewhere under the mapped library tree, so links created
   manually or by older runs are recognized automatically.
3. **Edit** — the Add screen pre-fills a form from the parsed `Meta`;
   every keystroke re-renders the destination preview through `naming`.
4. **Link** — `Service.Link` creates `Title (Year)/Season 01/` folders,
   hardlinks each file under its canonical name, and stores a
   `LinkRecord` (source → destination map plus episodes).
5. **Maintain** — `Service.UpdateRecord` renames links in place
   (`moveLinked`) and prunes the emptied folders; `Service.DeleteRecord`
   removes links and prunes folders, leaving sources untouched.
6. **Discovery** — `Service.Records` merges stored `LinkRecord`s with
   records reconstructed from the disk: every library file sharing an
   inode with a scanned download becomes a record grouped by its
   top-level library folder (title/year/quality parsed from the folder
   and file names, episode coordinates from both). Manually created
   links therefore show up on the Existing screen; editing one adopts it
   into the store, and IDs match, so linking the same item later never
   duplicates it.

## State

A single state directory (flag `-config`, `LINKRR_CONFIG_DIR`, or the OS
config dir) holds:

- `mappings.json` — category → (source, target, kind) wiring
- `links.json` — `LinkRecord`s for everything already linked

Writes are atomic (temp file + rename) and serialized by a mutex.

## TUI structure

`App` (root model) owns the tab bar, status line and screen routing.
Each screen implements a small `screen` interface (`Init`, `Update`,
`View`, `Capturing`, `id`) and shares a `uiContext` (service + namer +
flash-message callback). Domain messages are routed to their owning
screen regardless of which tab is visible, so background loads are never
lost.

## Naming conventions

| Content | Layout |
| ------- | ------ |
| Movie   | `Dune (2021)/Dune (2021) [2160p].mkv` |
| Series  | `Severance (2022)/Season 01/Severance (2022) - S01E05 [1080p].mkv` |
| Multi-episode | `... - S01E02-E03.mkv` |
| Multi-part movie | `... [2160p] - part2.mkv` |

Quality/codec/edition tags become bracket sections; titles, season and
episode numbers are editable in the forms before anything touches the
disk.
