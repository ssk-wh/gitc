# gitc — a terminal Git workspace

[**English**](README.md) · [简体中文](README.zh.md) · [Website](https://ssk-wh.github.io/gitc/)

[![Release](https://img.shields.io/github/v/release/ssk-wh/gitc?display_name=tag&sort=semver)](https://github.com/ssk-wh/gitc/releases)
[![Go](https://img.shields.io/badge/Go-1.27%2B-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![Platform](https://img.shields.io/badge/Windows%20%7C%20macOS%20%7C%20Linux-4B5563)](#)
[![Single binary](https://img.shields.io/badge/single%20binary-no%20runtime-2EA043)](#)
[![License](https://img.shields.io/badge/License-MITNC-4B5563)](LICENSE)

`gitc` is an interactive Git client for the terminal. Run `gitc` inside any repository and you get a full-screen workspace: projects, branches and commit details on the left; commit graph, diffs and command history on the right. It is fully usable with the keyboard or the mouse, and destructive actions always ask for confirmation.

## Why gitc

- **Fast**: a single Go binary with streaming history loading. First frame in a 10k-commit repository takes under 50ms.
- **Practical**: floating context menus, hover/click support, persistent branch colors, clear markers for today's commits, HEAD and worktree state.
- **Focused**: command history only records actions you initiated. Every slow Git call runs asynchronously, so the UI never blocks.
- **Portable**: Windows / macOS / Linux. The only runtime dependency is the system `git` (>= 2.20) — no Node, Python or database.

## Preview

![gitc main workspace](docs/images/gitc-main.png)

Context menus, inline search, commit details and copy feedback:

![gitc demo](docs/images/gitc-demo.gif)

## Highlights

- **Branch overview**: local/remote branches, tags and stashes in separate sections; current branch, upstream and sync state are always visible.
- **Commit graph**: commit-time ordering with a multi-lane graph; branches get 20 colors ordered by latest commit time.
- **Projects and worktrees**: manage multiple projects in one workspace. Worktrees appear in a tree and can be switched, created, locked, pruned or revealed in the file manager.
- **Remote repositories (SSH)**: enter `user@host` to connect to a remote machine — passwordless first, password on demand — then browse remote directories with the keyboard or mouse and pick a repository. Every Git operation runs on the remote.
- **Working tree**: staged, unstaged and untracked files in a tree; stage, unstage or discard a file, directory or everything, or add a path to `.gitignore`.
- **Commit actions**: details, checkout, branch creation, tags, cherry-pick, revert, reset, stash, push/pull/fetch.
- **Multi-select squash**: `Ctrl`-select consecutive commits and squash them; the editor collects the full messages of all selected commits.
- **Raw Git passthrough**: press `:` and run any Git command with a fixed `git ` prefix.
- **Command log**: `L` shows the original command plus its output for every operation, with running/success/error state.
- **Search**: `/` filters inline; `Enter` searches the full history.
- **Themes**: seven built-in themes, semantic color overrides, draggable and persisted pane dividers.
- **Safe and tidy**: secrets are redacted, destructive operations require confirmation, and external changes refresh automatically.

## Installation

### One command (recommended)

Linux / macOS:

```bash
curl -fsSL https://ssk-wh.github.io/gitc/install | bash
```

Windows (PowerShell):

```powershell
irm https://ssk-wh.github.io/gitc/install.ps1 | iex
```

The installer downloads the matching package from GitHub Releases, verifies its SHA256, and adds it to PATH. Use `GITC_VERSION` to pin a version. It connects directly to GitHub by default; a mirror is attempted only when `GITC_MIRROR` is explicitly set and the direct download fails.

Each release ships **installers** per platform:

- Windows: `gitc-{version}-windows-{amd64,arm64}.exe` — **double-click to install** (self-contained installer with the gitc binary embedded; adds it to the user PATH, then run `gitc` in PowerShell);
- Linux: `gitc-{version}-linux-{amd64,arm64}.deb` — install with `sudo dpkg -i` or a package manager (the one-line installer extracts the binary from the deb);
- macOS: `gitc-{version}-darwin-{amd64,arm64}.pkg` — double-click to install into `/usr/local/bin` (the one-line installer extracts the binary from the pkg).

> Every artifact name includes the version. Releases only ship installers: a self-contained Windows exe, a Linux deb and a macOS pkg. The install scripts and `gitc --update` download the matching package and extract the gitc binary.

> **Note**: `GITC_MIRROR` points to a third-party mirror. Third-party mirrors are not trusted sources and may alter downloads; please use them with caution. gitc connects to GitHub directly by default and never routes through a third party; avoid setting `GITC_MIRROR` unless you understand the risk.

### Other options

```bash
go install github.com/ssk-wh/gitc@latest   # requires Go 1.27+
```

Or build locally:

```powershell
build/build.ps1     # Windows
```

```bash
build/build.sh      # macOS / Linux
```

Local build scripts do not compress the binary; the GitHub Actions release workflow compresses release artifacts with `upx` (about 3 MB).

Pushing a `v*` tag runs a dedicated test job (`go vet` / `go test`) in GitHub Actions before building Windows / macOS / Linux (amd64 + arm64) and publishing the release.

## Quick start

```bash
cd /path/to/repo
gitc

gitc -C /path/to/repo  # open a specific repository
gitc --lang en         # English UI
gitc --lang zh         # Chinese UI (the default follows the system language)
gitc --theme ocean     # default / light / ocean / forest / fire / rose / high-contrast
gitc --update          # detect and install the latest release (may need sudo in /usr/bin)
gitc --check           # headless repository summary for CI/scripts
gitc --version
```

## Workspace

A lazygit-style workspace: every pane has a full border, its title is shown in the top-right corner, the row count appears as `x of y`, and the focused pane uses a green border.

- Left column: projects, branches, commit details. Right column: commits, working files, content, command log.
- The project pane supports multiple projects; additions are persisted in the repository's `.gitc-workspace`.
- The footer notification area shows operation results, command progress and tips. One tip is shown per launch.
- Commit rows show branch/remote/HEAD/tag badges; matching local and remote branches collapse to `master|origin`.
- Commit detail pages support scrolling; right double-click returns to the workspace.
- External Git changes are checked every 3 seconds; worktrees refresh about every 15 seconds.
- New versions are checked at startup and surfaced as an update badge in the footer.

## Remote repositories (SSH)

Use the project context menu or the command palette (`Ctrl+P` → "add remote project") and choose "add remote project (SSH)…", then enter `user@host` (you may also enter `user@host:/path` directly to skip browsing).

- Passwordless login via existing SSH keys or ssh-agent is tried first; otherwise a password prompt appears. The password stays in process memory only — never written to disk or logs.
- After login, a remote directory browser opens: `↑↓` to move, `Enter` to enter, `←` to go up, `s` to use the current directory; the mouse works too. If the selected directory is inside a Git repository, its repository root is used automatically.
- Projects appear as `host:repo`. Commit graph, branches, working tree, push/pull/stash and everything else run through `ssh` on the remote; nothing is cloned locally.
- Linux/macOS and Windows remotes are supported. A Windows remote needs Git for Windows (on PATH or in the default install location); a clear message appears when git is missing.
- Worktrees and "open in file manager" are unavailable for remote projects.
- New host keys are recorded automatically (`StrictHostKeyChecking=accept-new`) and still verified afterwards. Password auth requires the remote `sshd` to allow it and a local OpenSSH ≥ 8.4.

You can also open a remote repository directly from the CLI (passwordless SSH required):

```bash
gitc -C git@example.com:/srv/repo
```

## Keybindings

| Key | Action |
|-----|--------|
| `↑/↓` | Select/scroll in the current pane |
| `PgUp/PgDn`, `Ctrl+U/D` | Page up/down; full-page scroll in content |
| `Home/End`, `g/G` | First/last |
| `Tab` / `Shift+Tab` / `←` `→` | Cycle panes: projects → branches → commit info → commits → files → content → command log |
| `Alt+arrow` | Spatial pane focus |
| `Enter` | Checkout branch / commit details / focus content |
| `Space` | Working files: stage or unstage; directory: expand/collapse |
| `Ctrl+P` | Command palette: search and run any action |
| `c` / `A` | Commit / amend (`Ctrl+S` submits the message) |
| `a` / `u` | Stage all / unstage all |
| `D` | Working files: discard all changes (confirmation required) |
| `f` / `F` | fetch / fetch --prune |
| `p` / `P` | pull / push (prompts to set upstream when missing) |
| `z` / `Z` | stash / jump to the stash section |
| `v` | Filter commits by branch (or right-click the COMMITS title) |
| `b` or right-click | Context menu for branches/sections/commits/files/working changes/command history |
| `C` / `V` / `X` | cherry-pick / revert / reset (soft/mixed/hard) |
| `t` / `y` | Tag / copy sha and message |
| `m` / `B` | Branches: merge into current / rebase current onto selected |
| `d` / `r` / `n` | Branches: delete / rename / create; working files: discard |
| `o` | Stash: pop |
| `-` / `+` | Collapse / expand the current section |
| `M` | Continue or abort an in-progress merge/rebase |
| `/` | Inline search; `Enter` searches full history |
| `:` | Raw Git args |
| `T` | Cycle themes |
| `F5` / `R` / `L` / `?` | Refresh / command log / help |
| Right double-click / mouse back | Return from commit/file diff detail |
| `q` / `Ctrl+C` | Quit |

## Design notes

- **Streaming**: a single `git log` process streams commits in commit-time order. The first 200 rows render immediately; the rest arrive and lay out incrementally.
- **Branch coloring**: colors are assigned by latest branch commit; matching local/remote branches share a color. A multi-source BFS propagates the nearest branch color to each commit.
- **Async and cancellable**: mutations run in goroutines with a mutex to avoid `index.lock` contention; `Esc` cancels the current operation.
- **Safety**: branch deletion, discards, `reset --hard` and stash drops require confirmation; control characters are stripped; credentials in logs and errors are redacted.
- **Performance**: only visible rows are rendered; graph layout is O(n·lane); 50k commits lay out in about 20ms, with frames under 1ms.
- **Configuration**: `os.UserConfigDir()/gitc/config.json` stores the theme, semantic colors and pane sizes.

## Development

```bash
go test ./...            # unit + integration tests against real temporary repositories
go vet ./...
CGO_ENABLED=1 go test -race ./...   # race detector (requires gcc, e.g. WinLibs/MSYS2)
go test -bench . -benchmem ./internal/graph
```

Packages: `internal/git` (Git access), `internal/graph` (graph layout), `internal/ui` (Bubble Tea UI), `internal/config`, `internal/clipboard`, `internal/sanitize`, `internal/i18n`, `internal/update`, `internal/workspace`.

## Feedback & contributing

- Issues: [GitHub Issues](https://github.com/ssk-wh/gitc/issues)
- Releases: [GitHub Releases](https://github.com/ssk-wh/gitc/releases)
- Issues, pull requests and usage ideas are welcome. Please run `go vet ./...` and `go test ./...` before submitting.

---

If gitc is useful to you, a Star would be appreciated ⭐.
