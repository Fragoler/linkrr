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

Lists downloads found in the category directories that have no link
record yet.

| Key     | Action                                          |
| ------- | ----------------------------------------------- |
| `enter` | open the link form for the selected item        |
| `r`     | rescan all category directories                 |
| `/`     | filter the list                                 |

The form shows parsed metadata (title, year, quality, codec, edition,
season, kind) and the target library. Left/right cycles choices; every
edit re-renders the destination path preview. `ctrl+s` links, `esc`
cancels.

Example: downloading `[SubsPlease] Jujutsu Kaisen - 08 (1080p) [HEVC]`
in the `anime` category produces, after editing season to `1`:

```
/media/anime/Jujutsu Kaisen/Season 01/Jujutsu Kaisen - S01E08 [1080p].mkv
```

as a hardlink of the original file.

### 2 · Existing

Lists all `LinkRecord`s.

| Key     | Action                                                    |
| ------- | --------------------------------------------------------- |
| `enter` | edit metadata — the links are renamed in place on `ctrl+s` |
| `d`     | remove all hardlinks of the record (then `y` confirms)     |
| `r`     | reload records                                             |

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
