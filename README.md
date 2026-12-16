# csl

A fast status line for [Claude Code](https://code.claude.com/docs/en/statusline), in a single Go binary, with a builder that runs in your terminal.

```text
▸ project (✓ main) Opus 5.5(high | ⚡fast)
▸ Context ▰▰▰▱▱▱▱▱▱▱ 5h ▰▱▱▱▱▱▱▱▱▱ 7d ▰▰▰▰▱▱▱▱▱▱
▸ Duration (3m 5s) Cost ($0.123456) Added (42) Removed (7)
```

- **One static binary.** No `jq`, `bash`, Python or Node at runtime. `git` is used when present and replaced by a built-in implementation when it is not.
- **Fast.** A render takes well under a millisecond of work; the git status is cached, bounded by a timeout, and refreshed in the background for slow repositories.
- **Configurable.** A TOML file describes lines and segments; `csl edit` edits it with a live preview.

## Install

```sh
brew install --cask diaszano/tap/csl              # macOS
scoop bucket add diaszano https://github.com/Diaszano/scoop-bucket && scoop install csl  # Windows
go install github.com/Diaszano/csl/cmd/csl@latest  # any platform with Go
```

Or download an archive from the [releases page](https://github.com/Diaszano/csl/releases).

Then point Claude Code at it:

```sh
csl install
```

This sets `statusLine` in `~/.claude/settings.json` (a timestamped backup is written first, and an existing status line is only replaced after you confirm), creates `~/.config/csl/config.toml` from the default preset, and shows a preview. `csl install --project` writes `./.claude/settings.json` instead. `csl uninstall` removes the key again.

## Commands

| Command | What it does |
|---|---|
| `csl` | Renders the status line from the session JSON on stdin. This is what Claude Code runs. |
| `csl edit` | Opens the builder: lines and segments, styles with a color picker, theme, preset, sample and width, live preview. |
| `csl install` / `uninstall` | Adds or removes the `statusLine` entry in Claude Code's settings. |
| `csl init [--preset name]` | Writes a config from a built-in preset. |
| `csl preview [--sample name] [--input file] [--width N]` | Renders with sample data or your own JSON. |
| `csl themes` / `csl presets` | Lists the built-in themes and presets. |
| `csl doctor` | Checks the config, the installation, colors, git, the cache and render time. |
| `csl export` / `csl import <string>` | Shares a design as one line of text. |
| `csl version` | Prints the version. |

## Configuration

The config file is the first of: `$CSL_CONFIG`, `$XDG_CONFIG_HOME/csl/config.toml`, `%APPDATA%\csl\config.toml` (Windows), `~/.config/csl/config.toml`.

```toml
version = 1
theme = "catppuccin-mocha"   # catppuccin-mocha, catppuccin-latte, nord, dracula, gruvbox, tokyo-night, ansi
color_mode = "auto"          # auto, truecolor, 256, 16, none (NO_COLOR is honored)
timeout_ms = 80              # time budget for git per render

[[line]]
segments = [
  { type = "prefix", text = "▸", style = "purple" },
  { type = "dir", style = "bold blue" },
  { type = "git", style = "green", show = ["dirty", "branch", "ahead", "behind"],
    open = "(", close = ")", punct_style = "muted" },
  { type = "model", style = "bold purple" },
]

[[line]]
segments = [
  { type = "context", label = "Context", style = "italic cyan",
    levels = [ { at = 70, style = "yellow" }, { at = 90, style = "red" } ] },
  { type = "cost", format = "Cost ({value})", decimals = 2, style = "orange" },
]
```

Every segment accepts `style` (attributes `bold`, `dim`, `italic`, `underline`, a theme color, `#rrggbb`, `0`–`255` or an ANSI name, and `bg:<color>`), `format` (with `{value}` and segment-specific keys), `when` (conditions such as `{ field = "context_window.used_percentage", gte = 50 }`), `levels`, `priority` (lowest is dropped first when the terminal is narrow), `link` and `show_empty`.

Segments: `model`, `effort`, `fast`, `dir`, `project_dir`, `repo`, `git`, `context`, `tokens`, `exceeds_200k`, `rate_5h`, `rate_7d`, `spend_limit`, `cost`, `duration`, `api_duration`, `lines_added`, `lines_removed`, `lines`, `session`, `version`, `output_style`, `vim`, `agent`, `pr`, `worktree`, `added_dirs`, `prompt_cache`, `time`, `host`, `user`, `os`, and the utilities `text`, `prefix`, `separator`, `group` and `rotator`.

- `git` takes `show = [...]` with any of `dirty`, `branch`, `ahead`, `behind`, `staged`, `modified`, `untracked` and `stash`.
- `prompt_cache` exposes `{state}` (warm or cold), `{hit}` and `{expires}` to `format`, and styles the state through `value_styles`.
- `host` takes `mode = "short"` (default) or `"full"`.
- `rotator` shows one of its `children` at a time, changing every `interval` seconds (default 5). Set a refresh interval so it also turns while Claude Code is idle: `csl install --refresh-interval 5`.

Presets: `catppuccin-3l` (default, three lines), `minimal`, `compact` and `powerline`.

A broken config never blanks the bar: csl falls back to the default preset and `csl doctor` tells you why.

## Development

```sh
go test ./...                       # unit, golden and binary tests
go test ./internal/app -update      # rewrite golden files after an intended change
go test -run '^$' -bench . ./internal/app ./internal/gitinfo
```

CI runs the tests on Linux, macOS and Windows, checks that the binary stays under 15 MB, and fails a pull request whose benchmarks regress by more than 20 %.

With [mise](https://mise.jdx.dev) installed, `mise install` gets the pinned Go, GoReleaser, actionlint and shellcheck, and `mise run ci` runs what the CI `quality` job runs.

Pull requests need a branch named `<type>/<kebab-case>` and [Conventional Commits](https://www.conventionalcommits.org/) in the title and in every commit. Each push to `main` runs semantic-release: a `feat` or `fix` since the last version cuts a new one, updates `CHANGELOG.md`, and GoReleaser adds the binaries to the release.

## License

[MIT](LICENSE)
