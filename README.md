# pkgring

*One manifest to rule them all, one manifest to find them, one manifest to bring
them all, and in the terminal bind them.*

One manifest for every package manager: brew, flatpak, npm, go, cargo, composer,
GitHub releases, Compose Apps, and Gear Lever AppImages.

`pkgring` reads `~/Pkgringfile` (or `$PKGRINGFILE`) and drives whichever package
managers are installed on the machine. It tracks first-level apps only:
dependencies are installed automatically by each manager.

## Install

First install [`relget`](https://github.com/a2way-com/relget) (its README has
the bootstrap line), then:

```bash
relget install github.com/a2way-com/pkgring
```

`pkgring` needs `relget` on `PATH` for the `[relget]` manager and `composeget`
for `[composeget]`; every other manager is used when its CLI is installed. To
build from source: `go build -o pkgring .`

Shell completions:

```bash
pkgring completions bash > ~/.local/share/bash-completion/completions/pkgring
pkgring completions zsh  > ~/.zsh/completions/_pkgring
pkgring completions fish > ~/.config/fish/completions/pkgring.fish
```

## Commands

| Command | Description |
|---|---|
| `pkgring list [--json]` | Show the manifest |
| `pkgring installed [--json]` | What each manager has installed, and where |
| `pkgring check [--json]` | What is listed but not installed (exit 1 if any) |
| `pkgring install [--dry-run] [--manager=NAME] [manager:app]` | Install the manifest, one manager's entries, or one app and record it |
| `pkgring uninstall manager:app` | Remove one app and forget it |
| `pkgring update [--dry-run]` | Update every manager that has entries |
| `pkgring discover` | Add installed apps missing from the manifest |
| `pkgring clean [--save]` | Drop duplicates and uninstalled entries |
| `pkgring sync` | `discover` + `clean --save` |
| `pkgring edit` | Open the manifest in `$VISUAL`/`$EDITOR` |
| `pkgring version` | Print the version |
| `pkgring completions bash\|zsh\|fish` | Print a completion script |

Extra arguments after `manager:app` are forwarded to the manager:

```bash
pkgring install composer:laravel/installer -W
pkgring install flatpak:org.gnome.Calculator --user
```

## Manifest format

```ini
[brew]
ripgrep
cask:firefox

[flatpak]
org.gnome.Calculator
fedora:org.gnome.Calculator   # pin a remote

[npm]
typescript

[go]
golang.org/x/tools/gopls@latest

[cargo]
fd-find

[composer]
laravel/installer

[relget]
github.com/cli/cli
github.com/sharkdp/fd@v10.2.0

[composeget]
github.com/budhajeewa/composeapp-Memos
github.com/budhajeewa/composeapp-Immich@v1

[gearlever]
github.com/johannesjo/super-productivity:Super-Productivity-*.AppImage
example.com/downloads/SomeApp.AppImage
```

- `[manager]` sections: `brew`, `flatpak`, `npm`, `go`, `cargo`, `composer`,
  `relget`, `composeget`, `gearlever`.
- `#` starts a comment; inline comments after an entry are ignored.
- Brew casks: `cask:<name>`.
- Flatpak: plain `app-id` uses any configured remote, `remote:app-id` pins one.
- Go: `package[@version]`; without a version, `@latest` is used.
- Relget: `host/owner/repo[@tag]`, installed through the `relget` CLI (which
  must be on `PATH`); the host is required, and relget handles asset matching,
  extraction and its own state.
- Composeget: `host/owner/repo[@ref]`, installed through the `composeget` CLI
  (which must be on `PATH`); the host is required, and composeget clones the
  app into its apps folder (`~/Apps`, or `$COMPOSEGET_APPS_DIR`) and owns its
  compose lifecycle.
- Gear Lever: an AppImage update source, `url[:asset-glob]`, integrated
  through `flatpak run it.mijorus.gearlever`. `install` downloads the source
  and integrates it; an integrated copy is replaced only when Gear Lever
  reports an update. `update` and `uninstall` use Gear Lever's own updater
  and remover, and `discover` writes the source Gear Lever recorded. An
  entry with no source (a bare app name) is tracked but cannot be installed.
  Sources are written without a scheme; https is assumed.

The file is created from a template on first run. Writes are atomic and guarded
by an advisory lock (`~/Pkgringfile.lock`).

## JSON output

```bash
pkgring list --json
# {"apps":[{"manager":"npm","name":"typescript"}]}

pkgring check --json
# {"missing":[{"manager":"brew","name":"jq"}],"ok":false}
```

## Development

```bash
go build ./...
go test ./...
go vet ./...
go test -tags integration ./internal/manager   # against real managers
```

A devcontainer with the Go toolchain lives in `.devcontainer/`, and CI runs
gofmt, vet, tests (Linux and macOS) plus the integration test on macOS.

## Design

- `internal/manifest` parses and edits the `Pkgringfile`, preserving comments
  and layout, with an advisory file lock.
- `internal/manager` defines the `Manager` interface and one adapter per
  package manager; optional interfaces add flatpak origin checks and detailed
  listings.
- `internal/cli` implements the commands.
