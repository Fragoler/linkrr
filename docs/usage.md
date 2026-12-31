# Usage

## Run

```
linkrr                 # start the TUI
linkrr -version        # print version
linkrr -config DIR     # use DIR as the state directory
```

The state directory defaults to `$LINKRR_CONFIG_DIR`, then the OS config
dir (`$XDG_CONFIG_HOME/linkrr` on Linux, `%AppData%\linkrr` on Windows).
It holds `mappings.json` (category wiring) and `links.json` (records).

Hardlink note: qBittorrent downloads and the Jellyfin library must live
on the same filesystem/drive, otherwise the kernel refuses to create
links and linkrr reports an error.

## Screens

`tab` / `shift+tab` cycles screens; `alt+1..3` jumps directly;
`ctrl+c` quits.

### 1 · Add new

Master–detail layout. The left card lists downloads found in the
category directories that have no link record yet; the right card —
stretched to the right edge — shows the full metadata of the selected
item: editable fields (title, year, quality, codec, edition, season,
kind, target library), source info (release dir, release group, file and
episode counts) and a live destination preview.

| Key     | Action                                              |
| ------- | --------------------------------------------------- |
| `enter` | move focus into the right card and edit metadata    |
| `tab`   | next field (inside the right card)                  |
| `←`/`→` | change a choice field (kind, library)               |
| `ctrl+s`| link the item (inside the right card)               |
| `esc`   | back to the list (inside the right card)            |
| `r`     | rescan all category directories                     |
| `/`     | filter the list                                     |

Every keystroke re-renders the destination preview in the same card.
The card border highlights when it owns the keyboard; no modal windows.

Example: downloading `[SubsPlease] Jujutsu Kaisen - 08 (1080p) [HEVC]`
in the `anime` category produces, after editing season to `1`:

```
/media/anime/Jujutsu Kaisen/Season 01/Jujutsu Kaisen - S01E08 [1080p].mkv
```

as a hardlink of the original file.

### 2 · Existing

Same master–detail layout: linked records on the left, full metadata and
link info (target/source dirs, creation time, hardlink count) plus the
renamed-destination preview on the right.

Hardlinks that were created manually (outside linkrr) are discovered on
disk and listed here automatically — grouped per library folder, with
title/year/quality parsed from the names. Editing such a record adopts
it into linkrr's state; the Add screen hides items whose files are
already linked on disk.

| Key      | Action                                              |
| -------- | --------------------------------------------------- |
| `enter`  | move focus into the right card and edit metadata    |
| `ctrl+s` | apply the rename — links are renamed in place       |
| `esc`    | back to the list                                    |
| `d`      | remove all hardlinks of the record (then `y` confirms) |
| `r`      | reload records                                      |

Renaming keeps the sources untouched: linkrr renames the hardlinks,
recreates the season folders as needed and prunes the emptied ones.
Deleting removes only links and empty folders; the downloads stay
untouched.

### 3 · Mappings

Configures category → library wiring, persisted to `mappings.json`.

| Key     | Action                   |
| ------- | ------------------------ |
| `a`     | add a mapping            |
| `enter` | edit the selected mapping |
| `d`     | delete it (`y` confirms)  |

Each mapping has a qBittorrent category label, the download root, the
Jellyfin library root and the content kind (movie/series) that defines
the naming scheme.

## Development

```
task build     # build into bin/
task test      # go vet + go test -race
task run       # build and run
task snapshot  # local goreleaser snapshot (dist/)
```
