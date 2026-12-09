<p align="center">
  <img src="build/appicon.png" width="112" alt="SpaceGoat icon">
</p>

<h1 align="center">SpaceGoat</h1>
<p align="center"><b>See what's eating your disk space, then get it back.</b><br>
A fast, good-looking disk analyzer and cleaner for Windows, in the spirit of WinDirStat.</p>

<p align="center">
  <a href="../../releases/latest"><b>⬇ Download SpaceGoat.exe</b></a> ·
  Windows 10 / 11 · single 10 MB exe · no installer
</p>

![Explore view](docs/screenshots/explore.png)

## What it does

| | |
|---|---|
| **Map a whole drive in seconds** | A parallel scanner reads every folder (24 readers at once, straight from the NTFS directory listing) and shows live progress. |
| **Orbit, a new way to see space** | Instead of WinDirStat's treemap, folders are drawn as rings around the folder you're in. Big slices = big folders. Click a slice and the camera zooms into it; click the centre to zoom back out. Colour by folder or by file type. |
| **Sort everything** | By size, name, date modified or number of files. Biggest-first by default, with a share-of-folder bar on every row. Double-click a folder to open it. |
| **Scan all drives** | Every local drive in one map (like WinDirStat's "All local drives"), minus any drive you've excluded. |
| **Exclusions** | Leave out drives, folders, single files or name rules like `node_modules` and `*.iso`. Excluded items are skipped by scans, duplicate search and junk cleaning, and are remembered between runs. Right-click anything → *Exclude from scans*. |
| **Tick by date** | In Explore and Biggest files, tick everything modified on one day (or older than a week, month, 6 months or a year), untick the few you want to keep, and delete the rest in one go. |
| **Live delete progress** | Deleting shows a progress ring with the current item, space freed so far and a Stop button, then a "Freed X GB" summary. |
| **Clean up junk** | Finds the stuff that piles up on its own: your temp folder, Windows temp, Windows Update downloads, Delivery Optimization cache, crash dumps, error reports, thumbnail cache, Chrome/Edge/Brave/Firefox/Opera caches, Discord, VS Code, Teams, Steam web cache, shader caches, npm/pip/Gradle/Go caches, downloaded AI models and the Recycle Bin. Each one says in plain words what it is and whether it's safe. |
| **Find duplicates** | Compares real file contents (size → first 64 KB → full SHA-256), ignores hard links, and can tick "all but the oldest copy" in one click. |
| **Biggest files** | The 500 largest files on the drive, filterable by kind (videos, pictures, disk images, AI models…), tick and delete in one go. |
| **File types** | How much space each kind of file takes, plus a table of the top extensions (like WinDirStat's extension list). |

<p>
  <img src="docs/screenshots/explore-types.png" width="49%" alt="Orbit coloured by file type">
  <img src="docs/screenshots/ticked.png" width="49%" alt="Tick by date, then delete the ticked files">
  <img src="docs/screenshots/tick-by-date.png" width="49%" alt="The By date menu">
  <img src="docs/screenshots/delete-done.png" width="49%" alt="Delete finished: freed 21.3 GB">
  <img src="docs/screenshots/cleanup.png" width="49%" alt="Clean up junk">
  <img src="docs/screenshots/duplicates.png" width="49%" alt="Duplicates">
  <img src="docs/screenshots/exclusions.png" width="49%" alt="Exclusions">
  <img src="docs/screenshots/biggest.png" width="49%" alt="Biggest files">
  <img src="docs/screenshots/file-types.png" width="49%" alt="File types">
  <img src="docs/screenshots/scanning.png" width="49%" alt="Scanning">
</p>

<sub>Screenshots come from a demo drive made for the README. The browser preview used to take them runs on Linux, which is why the paths start with /tmp; on Windows they read C:\, D:\ and so on.</sub>

## Built to be safe

- **Recycle Bin by default.** Deleting from Explore, Duplicates or Biggest files moves things to the Recycle Bin. Permanent delete is a separate, unticked option in the confirmation.
- **Windows is off-limits.** The Windows folder, Program Files roots, your user profile root, `pagefile.sys`, `hiberfil.sys`, boot and recovery folders can't be deleted from SpaceGoat.
- **Junk cleaning keeps what's in use.** Temp files touched in the last 2 hours are left alone, files an app has open are skipped, and junctions/symlinks are removed as links, never followed.
- **Duplicates skip system and app folders** (Windows, Program Files, AppData, `node_modules`, `.git`, Steam libraries…) unless you switch on the advanced option.
- **OneDrive online-only files are never downloaded.** They count as 0 bytes on disk and are not hashed.
- `Windows.old` is measured but handed to Windows' own Disk Cleanup, the only safe way to remove it.

## Accessible

Works fully with the keyboard and with screen readers (NVDA, JAWS, Narrator). Every list announces each item as one sentence, e.g. *"Downloads, folder, 51.7 gigabytes, 12 percent, 127 files, modified 9 December 2026"*. Scan progress, results and deletions are announced. There's a reduce-motion switch, and the system "reduce animations" setting is respected.

| Keys | Does |
|---|---|
| `Ctrl` + `1`…`7` | Home, Explore, Clean up, Duplicates, Biggest files, File types, Exclusions |
| `↑` `↓` `Home` `End` `PgUp` `PgDn` | Move through a list; type letters to jump to a name |
| `Enter` / `→` | Open the selected folder |
| `Backspace` / `←` / `Alt`+`↑` | Up one folder (also the ↑ button above the list) |
| `Alt`+`←` / `Alt`+`→` | Back / forward through folders you visited (also the ← button and mouse side buttons) |
| `Delete` / `Shift`+`Delete` | Recycle Bin / permanent delete (always asks first) |
| `Space`, `Ctrl`+`A` | Tick one item / tick everything (then `Delete` removes the ticked items) |
| `Shift`+`F10` | More actions: open/show in Explorer, copy path, exclude from scans |
| `Ctrl`+`R` | Rescan |
| `F1` | Shortcut list |

## Run it

Download `SpaceGoat.exe` from [Releases](../../releases/latest) and double-click it. No install needed. It uses Microsoft Edge WebView2, which Windows 10 and 11 already include.

Some system junk (Windows Update cache, `C:\Windows\Temp`) and some protected folders need administrator rights. Use **Run as administrator** in the sidebar and SpaceGoat restarts elevated.

## Build from source

Needs [Go 1.22+](https://go.dev/dl/). No Node, no Wails CLI.

```powershell
go test ./internal/...
go build -trimpath -tags desktop,production -ldflags "-s -w -H windowsgui" -o SpaceGoat.exe .
```

(or just run `build.ps1`). Cross-compiling from Linux or macOS works the same way with `GOOS=windows GOARCH=amd64`.

The icon, manifest (per-monitor DPI, long paths) and version info live in `rsrc_windows_amd64.syso`, regenerated with `go run ./tools/genres`.

### Try the UI in a browser

`go run ./cmd/devserver -pick <folder>` serves the interface at http://127.0.0.1:34115 with the real Go engine behind it, which is handy for working on the frontend on any OS.

## How it's put together

```
main.go                  Wails window (WebView2) + bindings
internal/scan            parallel scanner, folder tree, views, chart data, file categories
internal/junk            junk categories and the cleaner
internal/dupes           three-pass duplicate finder
internal/exclude         exclusion rules (drives, folders, files, name patterns)
internal/platform        Windows APIs: drives, Recycle Bin (SHFileOperation), Explorer, elevation, protected paths
internal/core            the API the UI calls
frontend/dist            the UI: plain HTML/CSS/JS modules, no build step
  js/orbit.js            the radial chart (canvas, zoom camera, hit-testing)
  js/vlist.js            virtualised, screen-reader friendly list
```

On Windows the scanner calls `FindFirstFileExW` with `FIND_FIRST_EX_LARGE_FETCH` and `\\?\` long paths, reads size, date and reparse tag from the same call, and skips junctions and symlinks so nothing is counted twice.

## License

MIT
