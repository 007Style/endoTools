# endoTools — Design

> **Status: DRAFT 0.1.** This is the design phase that [`endoTools-plan.md`](endoTools-plan.md)
> (section 9) places after plan sign-off and before phase 2. The plan says *what* and *why*.
> This document says *exactly how*: the manifest schema, the on-disk state, the engine
> interfaces, and the screens.
>
> Section 12 lists decisions and open questions. All sections now have a first draft.
> Sections 2 and 3 were checked against the real tool specs and are ready for phase 2.
> `gopsutil` v4.26.11 (used by the gauge widgets) was confirmed to fetch from the module proxy.

| Section | State |
|---|---|
| 1. Scope and non-goals | Draft |
| 2. Manifest schema | Frozen as `schema: 1`, dry-run against 15 real specs |
| 3. Flag-kind inference | Dry-run against 15 real specs (3.5) |
| 4. On-disk state | Draft |
| 5. Engine interfaces | Draft |
| 6. Install pipeline | Draft |
| 7. Hand-off | Draft |
| 8. Screen mockups | Draft, all screens |
| 9. Theme tokens | Draft |
| 10. Widget contract | Draft |
| 11. Error and exit-code model | Draft |
| 12. Decisions and open questions | 8 decided, 0 open |

---

## 1. Scope and non-goals

**In scope for v1.0.0:** everything in plan sections 1 to 8.

**Non-goals** (written down so they are not re-litigated):
- endy does not wrap, proxy or capture a tool's output. It hands off and leaves.
- endy does not store tool source. Only installed release payloads live under `~/.endotools/`.
- No telemetry of any kind.
- No offline bundle containing every tool.
- No plugin system in v1.0.0 (plan section 7, "Later").
- No porting of Python tools to Go as part of this project.

---

## 2. Manifest schema (frozen as `schema: 1`)

The plan sketched one tool entry. This section fixes the whole file. Everything the menu,
forms, installer, updater and completions need must be derivable from it, with no second source.

This schema was dry-run against the 15 real `_factory/specs/*.json` files (section 3.5). The
changes that run forced are marked **(from the dry run)**.

### 2.1 Top level

```json
{
  "schema": 1,
  "bundle": "1.0.0",
  "generated": "2026-12-10T20:47:00Z",
  "categories": ["Network", "Processes", "Storage", "Security", "Scheduling", "Dev", "Utilities", "Fun", "Apps"],
  "tools": [ /* Tool */ ]
}
```

`schema` is an integer. endy refuses a manifest whose `schema` is higher than it understands
and says to upgrade endy. A lower schema is read through a migration function.

### 2.2 Tool

| Field | Type | Req | Notes |
|---|---|---|---|
| `name` | string | yes | Unique. Matches the binary name and `[a-zA-Z0-9._-]+` |
| `title` | string | yes | Short, shown in lists |
| `category` | string | yes | Must be in `categories` |
| `emoji` | string | no | Single grapheme. Omitted on `--plain` |
| `summary` | string | yes | One line, at most 100 columns |
| `description` | string | no | Long form for the detail screen. Markdown subset (bold, code) |
| `lang` | enum | yes | `go`, `shell`, `python`, `rust`, `swift`, `c`, `cpp` |
| `kind` | enum | yes | `cli` (default) or `gui` |
| `homepage` | string | no | Overrides `https://github.com/<repo>` |
| `repo` | string | yes | `owner/name` |
| `version` | string | yes | The version the bundle ships. Dotted number (`1.0.0`, `1.2`) |
| `platforms` | object | yes | `{macos, linux, windows}` each `full`, `partial`, `none`. Missing means `none`. **Describes what this bundle can deliver and run**, not what the tool's source could support: a tool with no Linux binary is `none` on Linux, with the reason in `platform_notes` |
| `platform_notes` | object | no | Per-OS one-line reason, shown on the detail screen |
| `install` | Install | yes | See 2.3 |
| `usage` | string | yes | Verbatim usage line |
| `flags` | array of Flag | yes | May be empty |
| `args` | array of Arg | no | Positional arguments |
| `examples` | array of Example | no | Scenario fill-ins |
| `traits` | object | no | `readonly`, `needs_sudo`, `long_running`, `destructive`, `exit_nonzero_means_finding` (all bool) |
| `health` | array of string | no | Argument vector used by the health widget, for example `["-w"]`. Absent means the tool is not a health source |
| `see_also` | array of string | no | Tool names |
| `notes` | string | no | Plain text, shown on `info` |

### 2.3 Install

```json
{ "kind": "archive", "asset": "{name}-{version}-{os}-{arch}.{ext}",
  "checksums": "SHA256SUMS.txt",
  "bins": [{ "path": "{base}/{name}{exe}", "name": "lsdisk" }],
  "os_names": { "macos": "darwin" } }
```

The survey of the real releases (every asset inspected) forced these rules **(from the survey)**: one tool can ship
several binaries, the binary name can differ from the tool name, some releases are a bare executable with no
archive, some have no checksum file, and some ship for one OS and architecture only.

| Field | Applies to | Notes |
|---|---|---|
| `kind` | all | `archive`, `bare`, `wheel`, `dmg`, `app` |
| `asset` | all | Template. Variables: `{name}`, `{version}`, `{os}`, `{arch}`, `{ext}` (`zip` on Windows, otherwise `tar.gz`), `{exe}` (`.exe` on Windows, otherwise empty) |
| `asset_by_os` | optional | `{macos, linux, windows}` templates that replace `asset` per OS. `piKillView` names its Linux asset differently from its macOS one |
| `tag` | optional | Release tag template. Default `v{version}`. `PortWatch` is `v1.0` and `piKill` is `v1.2`, so `version` is a dotted number, not strict SemVer |
| `checksums` | optional | Either an asset name (`SHA256SUMS.txt`) or the literal `digest`, meaning the `sha256:` value GitHub reports for the asset itself. All 199 assets across the 50 releases have a digest, so `digest` works for every release that has no checksum file. Absent means "not verified" (section 12, decision 3) |
| `targets` | optional | Explicit `["macos/arm64", "linux/amd64"]`. Absent means every OS whose `platforms` entry is not `none`, times `arch` (default both). `netPing` and `pulse` ship `macos/arm64` only |
| `exclude` | optional | Targets to remove from the derived set, for example `["windows/arm64"]` for `piKill` |
| `bins` | `archive`, `bare`, `wheel` | List of `{path, name}`. `path` is the executable inside the archive and may use the variables above plus `{base}` (the asset name without its extension). `name` is the command linked into `~/.endotools/bin`. `qcrypt` has two entries (`qencrypt`, `qdecrypt`), `netPing` has `name: netping`. For `bare`, `path` is omitted (the asset is the executable). For `wheel`, `path` is relative to the venv `bin/` |
| `os_names` / `arch_names` | all | Per-tool mapping when a release says `darwin` for `macos`, or `x86_64` for `amd64` |
| `app` | `dmg`, `app` | `.app` bundle name inside the image (`dmg`) or the zip (`app`) |
| `package` | `wheel` | Python distribution name, which can differ from the tool name (`dtop` is published as `ddtop`) |
| `python` | `wheel` | Minimum interpreter, for example `">=3.10"`. Checked before anything is downloaded |

Removed from the first draft: `installer` (`gitPulse` and `procTree` ship the binary itself next to an `install.sh` that only copies it to `/usr/local/bin` with sudo, so `archive` takes the binary directly and endy never runs a script it did not write), `zip-bin` (an `archive` picks tar or zip from the asset extension), and `script` with
`branch` and `file` (Tier 3 shell tools publish the bare script as a release asset with a digest, so `bare`
installs it verified, with no raw-file download and no branch to guess).

Asset naming is declared per tool, never guessed (plan section 2). `endy lint --live` resolves every target
against the live release and fails on a missing asset or a missing digest.

### 2.4 Flag

```json
{ "flag": "-full", "kind": "int", "arg": "PCT", "help": "Full threshold in percent",
  "default": "90", "min": 1, "max": 100 }
```

| Field | Notes |
|---|---|
| `flag` | The primary token, including dashes. `-t, --theme <THEME>` is **one** entry (`flag: "--theme"`, `aliases: ["-t"]`), so the form shows one row. The long form is primary when there is one |
| `aliases` | Other tokens for the same option. Unique across the tool, like `flag` |
| `kind` | `bool`, `int`, `float`, `string`, `duration`, `enum`, `path`, `pid`, `host`, `port` |
| `arg` | Placeholder name for non-bool kinds |
| `help` | One line |
| `default` | String. Shown as placeholder, not pre-filled, so the preview stays minimal |
| `choices` | Array. For `enum` the value must be one of them. For `string` they are only suggestions, offered by the picker but not enforced **(from the dry run)** |
| `os` | Array of `macos`, `linux`, `windows`. The flag only works there. Absent means everywhere. The form hides the row on other platforms **(from the dry run)** |
| `min`, `max` | Only for `int` and `port` |
| `repeatable` | bool. Flag may appear more than once |
| `requires` / `conflicts` | Arrays of flag tokens, checked by form validation |
| `hidden` | bool. `-V`, `-h` are generated as hidden meta flags, not form rows |

### 2.5 Arg (positional)

`{ "name": "TARGET", "kind": "host", "required": true, "variadic": false, "help": "..." }`

Positionals are not in the specs' `flags` list as separate fields. They appear there as rows whose left cell does not start with `-` (`PACKAGE`, `HOST[:PORT]`, `HOST|IP`). The generator turns those rows into `args`. `[...]` means optional and `...` means variadic.

**Usage with alternative forms (from the dry run).** Four of the 15 tools (`lsroute`, `brewwhy`, `lscert`, `lsrosetta`) have several usage lines, such as `lscert HOST...` versus `lscert -l` versus `lscert -f FILE.pem`. A single flat flag list would let the form build a nonsense command (`-l` together with a host). So a tool may declare `modes`:

```json
"modes": [
  { "name": "probe",  "title": "Probe a server",  "flags": ["-w","-v","-days","-sni","-t","-j"], "args": ["HOST"] },
  { "name": "local",  "title": "Local store",     "flags": ["-w","-l"],                           "args": [] },
  { "name": "file",   "title": "Check a file",    "flags": ["-w","-f"],                           "args": [] }
]
```

When `modes` is present the form first asks which mode, then shows only that mode's rows. When absent, there is one implicit mode containing everything. `modes` is hand-written, never inferred, because the usage text is free-form.

### 2.6 Example

`{ "title": "Is anything about to fill up?", "argv": ["-w"], "note": "optional one-liner" }`

`argv` is a vector, not a string, so selecting an example fills the form without parsing shell
syntax. The generator builds it from the spec's `examples` and from the backticked commands in
`scenarios` (section 3.5 gives the measured yield). Only a command that is **one program, no
shell operators** converts. Anything with `&&`, `||`, `|`, `;`, redirection or `$` is dropped
from `examples` and kept in `notes`, because endy runs one command, not a shell line.

An example may carry `"sudo": true` when the original command started with `sudo`. The form
then shows the sudo marker in the preview (plan section 4) and does not store `sudo` in `argv`.

### 2.7 Validation rules (enforced by `endy lint`)

1. `name` is unique and every `see_also` target exists.
2. `category` is declared.
3. Every `flag` and `aliases` token is unique within a tool.
4. `enum` has at least two `choices`. `int` has `min <= max`.
5. Every target resolves its asset on the live release (`--live`), and every asset has a digest or a named checksum file. Offline: every target's OS is not `none`, and every platform marked `full` or `partial` has at least one target.
6. A `gui` tool has `install.kind` of `dmg`, `app` or `bare` (`piKillView` is a bare Fyne binary). A `cli` tool never has `dmg` or `app`.
7. A tool in the bundle has non-empty `summary`, `repo`, `usage`.
8. `repo` starts with `007Style/` unless `allow_repo_owners` is set (section 12).
9. Every flag token used in an example's `argv` exists in the tool's `flags` (and in the chosen mode, if `modes` is used). The dry run checked 76 real commands and found no misses, so this rule is cheap to hold.
10. A tool that has `health` also has `traits.readonly` (section 12, decision 7).
11. Every `modes[].flags` entry exists in `flags`, and every `modes[].args` entry exists in `args`.
12. `description`, if present, uses only the supported subset: `**bold**`, `` `code` ``, paragraph breaks.
13. `dmg` and `app` kinds have `checksums` (section 12, decision 3). Every `bins` entry has a unique `name`, and `archive`/`wheel` have at least one entry.

---

## 3. Flag-kind inference

The plan's example manifest has `kind` on every flag, but the `_factory` specs do not. In
[`lsdisk.json`](../_factory/specs/lsdisk.json), flags are `[["-full PCT", "help"], ...]` pairs
with no type. The generator therefore has to infer the kind. This is the part most likely to be
wrong, so it is specified here and is reviewed by hand once per tool.

### 3.1 Rules, in order

1. Split the left cell on ` / `. Each part is one flag, except a part that does not start with `-`, which is a **positional** (section 2.5). `-V` and `-h` become `hidden`.
2. No argument token after the flag: `bool`.
3. Argument token present, match on its **name**:

| Placeholder name | Kind |
|---|---|
| `N`, `PCT`, `COUNT`, `SECONDS`, `SEC`, `DAYS`, `LINES`, `HOURS`, `MB` | `int` |
| `DUR`, `DURATION`, `TIMEOUT` | `duration` |
| `PORT` | `port` |
| `PID` | `pid` |
| `HOST`, `ADDR`, `IP` | `host` |
| `FILE`, `PATH`, `DIR` | `path` |
| `KEY`, `KIND`, `SRC`, `SOURCE` | `enum` if the help lists two or more backticked values, `string` with `choices` as suggestions if it says `e.g.` |
| `A\|B\|C` | `enum` with those choices |
| anything else, such as `TEXT`, `NAME`, `APP`, `DIRS` | `string` |

4. If the help text contains `(default X)`, capture `X` into `default`. Defaults written in prose (`default 90`, `default: allowed only`) are captured when they follow the word `default` and are one token.
5. A help text that starts with `macOS:` or `macOS only:` sets `os: ["macos"]` on that flag.
6. A range in the help text or placeholder (`1-100`, `<0-100>`) sets `min` and `max`. **The `_factory` specs contain no ranges, but `cowntdown --glitch <0-100>` does**, so the rule stays and applies to the shell and Rust/C tools.

7. **Long flags and set-valued options (from the survey).** `banner`, `cowntdown`, `netPing`, `dtop`, `qrTxtGen`, `solveDaCube`, `gitPulse` and `endoshell` use `--long` flags. A flag token is any `-x` or `--long`, and `-t, --theme <THEME>` becomes one entry with an alias (section 2.4). The value is always passed as a **separate argv element** (`--color red`, never `--color=red`), which every parser involved accepts. An argument written `{2,5,10}` or `{L,M,Q,H}` (argparse) or listing values in a `(red, green, ...)` parenthesis is an `enum` with those `choices`, and a numeric `{...}` list keeps the values as strings. `<n>` and `<c>` placeholders follow the table in 3.1 by name, so `<n>` is an `int`.
8. **Help-text dialects.** Three parsers are needed, selected by `help_style` in the catalog: `options-block` (the Tier 3 shell tools: an `OPTIONS` block, two-space-separated columns), `argparse` / `clap` (the `usage:` / `Options:` listing with a wrapped hanging indent), and `none` (full-screen TUIs `pulse` and `procTree`, which take no useful flags, and `procNow`, which has no `OPTIONS` block). `none` tools get their flags from the catalog by hand.

### 3.2 Overrides

The generator reads an optional `manifest/overrides/<tool>.json` merged on top of the
inference. Overrides exist because a wrong guess (`-t` is a duration in one tool and a count in
another) must be fixable without editing the original tool's spec. **Overrides never write back
to `_factory/specs`.**

### 3.3 Shell tools

For tools with no spec, the generator parses the `OPTIONS` block of `<tool> -h` and applies the
same rules. The output is committed and reviewed by hand. This runs at build time only.

### 3.4 What is deliberately not inferred

- `requires` and `conflicts`. Written by hand where it matters.
- `traits`. Written by hand, because a wrong `readonly` badge is worse than a missing one.
- `modes`. Written by hand, because the usage line is free text.
- `os` beyond the `macOS:` prefix rule. Platform quirks that are mentioned mid-sentence are caught by review, not by pattern.

### 3.5 Dry run against the real specs

The rules above were run (as a throwaway script, not committed) over all 15 `_factory/specs/*.json`
files. Results, so the generator's expected output is known before it exists:

| Measure | Result |
|---|---|
| Flag rows in the specs | 115 |
| Hidden meta flags (`-V`, `-h`) | 30 |
| Positional rows | 3 (`PACKAGE`, `HOST[:PORT]`, `HOST\|IP`) |
| `bool` | 40 |
| `int` | 15 |
| `string` | 13 |
| `enum` | 4 (`brewwhy -sort`, `cachehog -sort`, `lscron -s`, `lskeys -k`) |
| `string` with suggestions | 1 (`lsboot -k`, the help says `e.g.`) |
| `path` | 4 |
| `pid` | 3 |
| `duration` | 2 |
| Rows left unclassified | 0 |
| Spec keys that the manifest does not need | none unknown. The only extra keys are narrative (`quip`, `bullets`, `how`, `limits`, `tested`, `fun_fact`) |
| `examples` that convert to a clean `argv` | 43 of 48 |
| `scenarios` that carry a backticked command for the tool | 38 of 56 |
| Example and scenario commands whose flags all exist in the tool | 76 of 76 |
| Tools with several usage forms (need `modes`) | 4: `lsroute`, `brewwhy`, `lscert`, `lsrosetta` |
| Platform values in the specs | `full`, `partial`, `none`, which matches the manifest exactly |

The 5 examples that do **not** convert, and why:

| Tool | Command | Reason |
|---|---|---|
| `lsawake` | `lsawake -q && echo ... \|\| echo ...` | shell operators |
| `lssign` | `lssign -u && echo "all clear"` | shell operator |
| `lsperm` | `cp ... && lsperm -db /tmp/TCC.db -r` | two commands |
| `lslimit` | `lsfd -p 8248` | a different tool (becomes a `see_also` hint, not an example) |
| `lsunix` | `sudo lsunix -c` | converts once `sudo` is split out (section 2.6), so it is 44 of 48 with that rule |

**Consequences for the design:**

1. The 18 scenarios with no command are *questions with advice* ("Is it safe to delete ~/.m2?"). They stay on the detail screen as text. They do not become form shortcuts, and the detail screen must not show an empty "command" column for them.
2. Shell tools (Tier 3) will not have specs at all, so their examples and `modes` will be thinner. Phase 1 should make their `-h` output parseable (an `OPTIONS` block) so the generator has something to read.
3. The specs hold `subtitle` up to 93 columns, so the 100-column limit on `summary` fits without trimming.
4. All four multi-form tools (`lscert`, `lsroute`, `brewwhy`, `lsrosetta`) need `modes` before their forms are correct. That is hand-written work in phase 2 and should be scheduled for it. The other 11 specced tools have a single usage form.

---

## 4. On-disk state

```
~/.endotools/
  bin/                       symlinks, one per installed tool (put on PATH)
  tools/<name>/<version>/    payload
  tools/<name>/current       symlink to the active version directory
  tools/<name>/previous      symlink to the version rollback would restore
  cache/manifest.json        last fetched manifest
  cache/releases.json        latest-release lookups, with fetched-at timestamps
  cache/health.json          last health-widget results
  state.json
  config.toml
  history.log
```

`bin/<tool>` points at `tools/<tool>/current/<bin>`. Upgrade and rollback only repoint
`current` and `previous`, so the swap is a single atomic `rename` of a symlink.

### 4.1 `state.json`

```json
{
  "version": 1,
  "installed": { "lsdisk": { "version": "1.0.0", "pinned": false, "installed_at": "..." } },
  "favourites": ["lsdisk", "lscert"],
  "last_update_check": "2026-12-10T20:47:00Z",
  "last_args": { "lsdisk": ["-full", "70", "-w"] },
  "seen_tools": ["lsdisk"]
}
```

`state.json` is written to a temp file in the same directory and `rename`d over the original,
so a crash cannot leave a half-written file.

### 4.2 `config.toml`

```toml
theme = "dark"                 # dark, light, solarized, dosblue, matrix, amber
prefix = "~/.endotools"
update_threshold = 1           # pending updates before the banner appears
remember_flags = true
stay = false                   # same as --stay
splash = true                  # 0.8 s splash screen
update_check_hours = 6
widgets = ["clock", "gauges", "spark", "disks", "health", "totd", "updates", "recents", "favs", "tip"]
```

Unknown keys are ignored with a warning in `endy doctor`, not an error.

### 4.3 `history.log`

One line per run, append-only, tab-separated: `RFC3339 time`, `tool`, `version`, `cwd`,
`command line (shell-quoted)`. Written **before** the exec (plan section 4). Rotated at 1 MiB,
keeping one previous file. This is what *Recent runs*, *Try something new* and `--script` use.

---

## 5. Engine interfaces

The engine has no UI imports. Every operation is a plain function that the CLI subcommands and
the TUI both call (plan section 8). Signatures are indicative and will settle during phase 3.

```go
package manifest
func Load(r io.Reader) (*Manifest, error)
func (m *Manifest) Validate() []error
func (m *Manifest) Supported(p platform.Info) []Tool   // hides what this OS cannot run

package platform
type Info struct{ OS, Arch string; Interactive, HasDisplay bool }
func Detect() Info

package install
type Plan struct{ Tool Tool; From, To string; Steps []Step }
func Prepare(ctx context.Context, t Tool, version string) (Plan, error)
func Apply(ctx context.Context, p Plan, progress func(Event)) error   // atomic, leaves old version on failure
func Remove(name string) error
func Rollback(name string) error
func Pin(name, version string) error

package update
type Pending struct{ Tool, Installed, Latest string }
func Check(ctx context.Context, m *Manifest, st *state.State) ([]Pending, error)

package launch
func Build(t Tool, values form.Values) (argv []string, display string, err error)
func Exec(argv []string, stay bool) error                    // see section 7

package form
type Field struct{ Flag Flag; Value string; Err string }
func Validate(t Tool, v Values) []FieldError
func Preview(t Tool, v Values) string                         // correctly shell-quoted
```

`Apply` reports progress through a channel-fed `Event` (step name, bytes done, bytes total) so
the same code drives the TUI progress bar and the plain-text progress of `endy install`.

**Rule:** nothing under `internal/tui` may write to disk or touch the network directly. It calls
the engine.

---

## 6. Install pipeline

Each `install.kind` is a sequence of steps. Every step is named so the progress bar and the
failure message say exactly where it stopped.

### 6.1 `archive` (the common case)

```
resolve → download → verify → extract → stage → link → record
```

1. **resolve**: expand the `asset` template for this `{os}` and `{arch}`. Resolve against the release for `version`.
2. **download** into `~/.endotools/tmp/<name>-<version>.part`, with resume disabled in v1.0.0.
3. **verify**: SHA-256 against `checksums`. A mismatch deletes the download and stops. When the tool has no `checksums`, the UI states "not verified" (see 12.3).
4. **extract** into `tools/<name>/<version>.staging/`. Reject any entry whose path escapes the directory (zip-slip).
5. **stage**: confirm every `bins[].path` exists and is executable, then rename the staging directory to `<version>`.
6. **link**: repoint `previous` at the old `current`, then `current` at the new one, then refresh `bin/<name>`.
7. **record** in `state.json`.

A failure before **link** touches nothing that is already installed. This is the property the
"corrupted download" fixture test (plan section 8) must prove.

### 6.2 Other kinds

| Kind | Differences from `archive` |
|---|---|
| `bare` | The asset is the executable (a Go binary, or a Tier 3 shell script). No extract. Verify, `chmod +x`, then link. Name comes from `bins[0].name` |
| `app` | Unzip, copy `app` to `~/Applications` (or `/Applications` if writable and asked), no link |
| `dmg` | download → verify → `hdiutil attach` → copy `.app` → `hdiutil detach` → optional launch. Detach runs in a `defer`, so a failed copy still unmounts |
| `wheel` | Download the release's `.whl`, verify it, then `python3 -m venv tools/<name>/<version>/venv` and `pip install <wheel>` so its dependencies resolve from PyPI. The console script in `venv/bin/<bin>` is what `bin/<name>` links to. The interpreter version is checked **before** anything is downloaded |

### 6.3 Install all

Runs the same pipeline in a loop over `Supported()` tools that are not installed. One failure
does not stop the run. The final summary lists succeeded, failed (with the failing step) and
skipped (with the reason, for example "macOS only").

---

## 7. Hand-off

Detailed behaviour behind plan section 4.

1. The TUI model returns a `RunRequest{Argv, Stay}` and quits.
2. `main` has the terminal restored by Bubble Tea at this point (alt screen, raw mode, cursor).
3. It appends the line to `history.log`, then prints the dimmed command line.
4. Unix: `syscall.Exec(path, argv, os.Environ())`. The endy process is replaced.
5. Windows: `exec.Command` with inherited stdio, forward the exit code.
6. `--stay`: run as a child instead of `Exec`, wait, print `press Enter to return to endy`, re-enter the menu.

`argv[0]` is resolved through `~/.endotools/bin` first, then `PATH`, so a tool the user has
installed some other way still launches. `endy doctor` reports when the two differ.

**Edge cases to test:** the tool is missing after a manual delete (offer to reinstall rather than
failing with `ENOENT`), the path contains spaces, the terminal is not a TTY (refuse to open the
menu, print a hint pointing at `endy list` and `endy run`).

---

## 8. Screen mockups

All mockups are 80×24, which is the minimum for the dashboard. Smaller sizes fall back to the
plain menu (plan section 5). Colours are named by theme token, not by value.

### 8.1 Home

```
┌ endoTools 1.0.0 ───────────────────────────────── 20:47  mac.local  up 3d 4h ┐
│  ⬆ 3 updates available — press U to upgrade all                              │
├─────────────────────────┬────────────────────────────────────────────────────┤
│  Network           (6)  │  lsdisk   💽  Disk space and health                │
│  Processes         (9)  │  Every mounted disk: how full, how busy, what is   │
│▸ Storage           (4)  │  about to go wrong.                                │
│  Security          (5)  │                                                    │
│  Scheduling        (3)  │  installed 1.0.0   ✔ up to date   read-only        │
│  Dev               (7)  │  macOS full   Linux full   Windows partial         │
│  Utilities         (5)  │                                                    │
│  Fun               (3)  │  CPU ▕████░░░░░░▏ 38%   MEM ▕███████░░░▏ 71%      │
│  Apps             (14)  │  ▁▂▃▅▃▂▁▂▃▄▅▆▅▃▂ net     ▁▁▂▁▁▁▃▁▁▁▁▂ disk         │
├─────────────────────────┴────────────────────────────────────────────────────┤
│  ⚠ 1 needs attention: lsdisk — /System/Volumes/Data 91% full                 │
│  Tip: lsdisk -io 5 shows which disk is busy right now                        │
├──────────────────────────────────────────────────────────────────────────────┤
│  ↑↓ move  Enter open  / search  f fav  i install  u upgrade  ? help  q quit  │
└──────────────────────────────────────────────────────────────────────────────┘
```

- The right pane follows the cursor. It shows the highlighted category's top tool until a tool is chosen.
- Counts in parentheses are tools **supported on this platform**, because unsupported tools are hidden (plan decision 4).
- Row of widgets collapses first when height drops below 24: sparklines, then gauges, then tip, then health.

### 8.2 Tool detail

```
┌ Storage › lsdisk ────────────────────────────────────────────────────────────┐
│  💽 lsdisk 1.0.0                                 ✔ installed   read-only     │
│  Every mounted disk: how full, how busy, what is about to go wrong           │
│                                                                              │
│  Usage    lsdisk [-a] [-w] [-full PCT] [-io SECONDS] [-c TEXT] [-v]          │
│  Platform macOS full · Linux full · Windows partial                          │
│  Repo     007Style/lsdisk                                                    │
│                                                                              │
│  Scenarios                                                                   │
│  ▸ Is anything about to fill up?                       lsdisk -w             │
│    The disk has space but I get "No space left"        lsdisk                │
│    Which disk is hammering?                            lsdisk -io 5          │
│                                                                              │
│  [ Enter  Configure and run ]   [ h  Help ]   [ o  Repo ]   [ r  Release ]  │
└──────────────────────────────────────────────────────────────────────────────┘
```

If the tool is not installed, the primary button becomes **Install**, and Run is disabled
with the reason shown. Choosing a scenario opens the form pre-filled from its `argv`.

### 8.3 Flag form

```
┌ lsdisk ─ configure ──────────────────────────────────────────────────────────┐
│  [x] -w        Only mounts with problems; exit 1 if any                      │
│  [ ] -a        Include system, virtual and hidden mounts                     │
│  [ ] -v        Show mount options                                            │
│  -full  [70    ]  PCT      "Full" threshold in percent  (default 90)         │
│▸ -io    [      ]  SECONDS  Also sample device throughput  ⏱ long-running     │
│  -t     [      ]  DUR      Unresponsive-mount timeout  (default 3s)          │
│  -c     [      ]  TEXT     Path, device or type contains TEXT                │
│                                                                              │
│  Command   lsdisk -w -full 70                                                │
│  ✔ valid                                                                     │
│                                                                              │
│  [ Enter  Run ]   [ c  Copy command ]   [ Esc  Back ]                        │
└──────────────────────────────────────────────────────────────────────────────┘
```

- The **Command** line is always visible and is updated on every keystroke.
- A field with an error shows the message under the preview and turns the Run button inert.
- Flags are ordered: bools first, then value flags in manifest order, then positionals last.
- `destructive` tools add a confirmation line that re-prints the final command.

### 8.4 Splash

Shown for 0.8 s, any key skips. Skipped entirely with `--plain`, when not a TTY, or when
`config.toml` sets `splash = false`.

```
┌──────────────────────────────────────────────────────────────────────────────┐
│                                                                              │
│                                                                              │
│                  █▀▀ █▄ █ █▀▄ █▄█                                            │
│                  ██▄ █ ▀█ █▄▀  █      endoTools 1.0.0                        │
│                                       45 tools · 3 updates                   │
│                                                                              │
│                  the SMIT of the Daneyand toolbox                            │
│                                                                              │
│                                                                              │
│                  From the minds of IBM Bob & Daneyand                        │
└──────────────────────────────────────────────────────────────────────────────┘
```

The logo uses the gradient token pair (section 9). The counts come from the cached manifest, so
the splash never waits on the network.

### 8.5 Category list

Reuses the Home screen (8.1). Pressing Enter on a category moves focus to the right pane, which
becomes a tool list for that category. There is no separate screen.

```
│  Storage           (4)  │  ▸ lsdisk     Disk space and health           ✔ 1.0.0 │
│                         │    cachehog   What is eating cache space      ✔ 1.0.0 │
│                         │    lsdup      Duplicate files                 ⬇ 1.0.0 │
│                         │    treemap    Disk usage treemap              ⬇ 1.0.0 │
```

Status column: `✔` installed and current, `⬆` update available, `⬇` not installed,
`▪` pinned, `⚠` installed but broken (link or checksum problem found by `doctor`).

### 8.6 Help viewer

The tool's own `-h` output in a scrollable pane. It is run through the endoTools copy, with a 3 s
timeout, and cached per version. If the tool is not installed, it shows the manifest `usage` and
flag table instead and says so.

```
┌ lsdisk -h ───────────────────────────────────────────────────── 12/48  25% ┐
│  lsdisk - every mounted disk: how full, how busy, what is wrong              │
│                                                                              │
│  USAGE                                                                       │
│    lsdisk [-a] [-w] [-full PCT] [-io SECONDS] [-c TEXT] [-v]                 │
│                                                                              │
│  OPTIONS                                                                     │
│    -a          Include system, virtual and hidden mounts                     │
│    -w          Only mounts with problems; exit 1 if any                      │
│                                                                              │
│  Search: /inode█                                      2 matches  n/N next    │
├──────────────────────────────────────────────────────────────────────────────┤
│  ↑↓ PgUp PgDn scroll   / search   Esc back                                   │
└──────────────────────────────────────────────────────────────────────────────┘
```

### 8.7 Manage

Install, upgrade, pin, remove. It also hosts **Install all tools**. Rows can be multi-selected
with Space, and one action key applies to the selection.

```
┌ Manage ──────────────────────────────────────────────────── 12 installed ────┐
│  [x] lsdisk      1.0.0 → 1.0.1   ⬆ update       installed 3d ago             │
│  [x] lscert      1.0.0           ✔ current                                   │
│  [ ] lsports     —               ⬇ not installed                              │
│  [ ] banner      1.0.0           ⚠ shadowed by /usr/bin/banner                │
│                                                                              │
│  ▸ Install all tools (33 not installed, 6 hidden: macOS only)                │
├──────────────────────────────────────────────────────────────────────────────┤
│  Space select  i install  u upgrade  p pin  r rollback  d remove  a all      │
└──────────────────────────────────────────────────────────────────────────────┘
```

While running, the list is replaced by the progress view. It is driven by the engine's `Event`
stream (section 5), so `endy install` prints the same steps as plain text.

```
┌ Installing 3 of 33 ──────────────────────────────────────────────────────────┐
│  ✔ lsawake    1.0.0   installed                                              │
│  ✔ lsperm     1.0.0   installed                                              │
│  ▸ lslimit    1.0.0   download   ████████████░░░░░░░░   61%  1.8 MB/s        │
│    lsrosetta  1.0.0   waiting                                                │
│                                                                              │
│  ✖ 0 failed   ⏭ 0 skipped                                                    │
├──────────────────────────────────────────────────────────────────────────────┤
│  Esc  cancel after current tool                                              │
└──────────────────────────────────────────────────────────────────────────────┘
```

A cancel never interrupts a `link` step. It waits for the current tool to finish `record`, so
the state file and the links stay consistent. The final summary lists succeeded, failed (with
the failing step) and skipped (with the reason).

### 8.8 Search

`/` opens it from anywhere. Fuzzy match over name, title, summary and flag help, ranked: name
exact, name prefix, name fuzzy, summary, flag help. Results update on every key.

```
┌ Search ──────────────────────────────────────────────────────────────────────┐
│  / open ports█                                                               │
├──────────────────────────────────────────────────────────────────────────────┤
│▸ lsports   Network   Listening and connected TCP/UDP ports      ⬇            │
│  lstcp     Network   TCP connections by state                   ✔            │
│  lsunix    Network   Unix-domain sockets                        ✔            │
│  lsfd      Processes Open files per process       (flag: -p PID)  ✔          │
├──────────────────────────────────────────────────────────────────────────────┤
│  Enter open   Tab category filter   Esc back                                 │
└──────────────────────────────────────────────────────────────────────────────┘
```

When a result matched on a flag, the matching flag is shown, and Enter opens the form with
that flag focused.

### 8.9 About and what's new

Bundle version, endy version, Go version, platform, the manifest date, and per-tool release
notes. In v1.0.0 release notes are the tool's `notes` field. Rendering GitHub release bodies is
a v1.1 item (plan section 7).

```
┌ About ───────────────────────────────────────────────────────────────────────┐
│  endoTools 1.0.0   endy 1.0.0   go1.27.5   darwin/arm64                      │
│  manifest 2026-12-10   45 tools · 12 installed · 1 pinned                    │
│                                                                              │
│  What's new in 1.0.0                                                         │
│    First bundle release: Tier 1 to 5 tools and the Apps section.             │
│                                                                              │
│  github.com/007Style/endoTools                                               │
│  From the minds of IBM Bob & Daneyand                                        │
└──────────────────────────────────────────────────────────────────────────────┘
```

### 8.10 Apps section

Same list as 8.5, with a `GUI` badge. Installing walks through the DMG steps with each one
visible and cancellable (plan section 6).

```
┌ Apps › beeMon ───────────────────────────────────────────────────────────────┐
│  🐝 beeMon 1.0.0                                          GUI   macOS only   │
│  Menu-bar system monitor                                                     │
│                                                                              │
│  Not installed in /Applications.                                             │
│                                                                              │
│    ✔ download          beeMon-1.0.0.dmg (6.2 MB)                             │
│    ✔ verify            sha256 matches                                        │
│    ▸ mount             /Volumes/beeMon                                       │
│      copy              → /Applications/beeMon.app                            │
│      unmount                                                                 │
│      launch            open -a beeMon                                        │
│                                                                              │
│  macOS may show a first-launch Gatekeeper prompt for apps that are not       │
│  notarised. endy cannot skip it.                                             │
├──────────────────────────────────────────────────────────────────────────────┤
│  Enter continue   Esc cancel (unmounts if mounted)                           │
└──────────────────────────────────────────────────────────────────────────────┘
```

A `dmg` install requires a checksum (section 12, decision 3). If a copy over an existing
`.app` is needed, it asks first and moves the old one to the Trash rather than deleting it.

### 8.11 Plain-menu fallback

Used when the terminal is below 80×24, when `NO_COLOR` is set, when `--plain` is given, or when
`TERM=dumb`. No box drawing, no widgets, no mouse. It is a numbered list so it also works over
a slow or screen-reader terminal.

```
endoTools 1.0.0  (3 updates available)

  1) Network     6
  2) Processes   9
  3) Storage     4
  ...
 q) quit   /) search   ?) help

Choose: 3
```

The flag form in plain mode asks one question per flag (`-full PCT [90]:`), prints the final
command, and asks `Run? [Y/n]`.

### 8.12 `endy doctor` output

Plain text, not a TUI screen, so it can be pasted into a bug report. Exit code is 1 if any line
is a problem (section 11).

```
endy doctor
  ✔ endy 1.0.0, manifest 1.0.0 (2026-12-10)
  ✔ ~/.endotools/bin is on PATH (after system dirs)
  ✔ 12 tools installed, all links resolve
  ✔ checksums match for 12 installed payloads
  ⚠ banner is shadowed by /usr/bin/banner
      run the endoTools copy with: endy run banner   or   ~/.endotools/bin/banner
  ⚠ gitPulse: not verified (release has no checksum file)
  ✖ dtop: needs Python >= 3.9, found 3.8.10
  ✔ network: github.com reachable

1 problem, 2 warnings
```

---

## 9. Theme tokens

One struct. **No colour literal appears anywhere except `theme.go`.** Every screen, widget and
gauge asks the active theme for a style.

```go
package tui

type Theme struct {
    Name     string
    Bg       lipgloss.Color // page background; empty means the terminal's own
    Fg       lipgloss.Color // body text
    Dim      lipgloss.Color // hints, key legends, dimmed command echo
    Accent   lipgloss.Color // titles, focused border, links
    Good     lipgloss.Color // installed, valid, gauge under 60%
    Warn     lipgloss.Color // update available, gauge 60-85%
    Bad      lipgloss.Color // error, gauge over 85%, destructive
    Border   lipgloss.Color // unfocused panes
    Select   lipgloss.Color // selected row background
    SelectFg lipgloss.Color // selected row text
    Badge    lipgloss.Color // read-only / GUI / pinned badge text
    GradA    lipgloss.Color // title bar and splash gradient start
    GradB    lipgloss.Color // title bar and splash gradient end
}

func Active() Theme            // from config, falling back to dark
func (t Theme) Style(role Role) lipgloss.Style
```

### 9.1 Built-in themes

Values are 24-bit. Lip Gloss downgrades them to 256 or 16 colours on terminals that need it.

| Token | dark | light | solarized | dosblue | matrix | amber |
|---|---|---|---|---|---|---|
| `Bg` | terminal | terminal | `#002b36` | `#0000aa` | `#000000` | `#1a0f00` |
| `Fg` | `#e6e6e6` | `#1f2328` | `#93a1a1` | `#aaaaaa` | `#33ff66` | `#ffb000` |
| `Dim` | `#7a7a7a` | `#6a737d` | `#586e75` | `#5555ff` | `#118833` | `#8a5f00` |
| `Accent` | `#3b82d4` | `#0b5cad` | `#268bd2` | `#55ffff` | `#99ffbb` | `#ffd060` |
| `Good` | `#3fb950` | `#1a7f37` | `#859900` | `#55ff55` | `#33ff66` | `#ffb000` |
| `Warn` | `#d29922` | `#9a6700` | `#b58900` | `#ffff55` | `#ccff33` | `#ffd060` |
| `Bad` | `#f85149` | `#cf222e` | `#dc322f` | `#ff5555` | `#ff3366` | `#ff6a00` |
| `Border` | `#444c56` | `#d0d7de` | `#073642` | `#aaaaaa` | `#118833` | `#8a5f00` |
| `Select` | `#264f78` | `#ddf4ff` | `#073642` | `#00aaaa` | `#0a3d1a` | `#4a2c00` |
| `SelectFg` | `#ffffff` | `#1f2328` | `#eee8d5` | `#000000` | `#ccffdd` | `#ffe9b0` |
| `Badge` | `#7c5cd8` | `#6639ba` | `#6c71c4` | `#ff55ff` | `#99ffbb` | `#ffd060` |
| `GradA` | `#3b82d4` | `#0b5cad` | `#268bd2` | `#55ffff` | `#33ff66` | `#ffb000` |
| `GradB` | `#7c5cd8` | `#6639ba` | `#6c71c4` | `#ffffff` | `#ccff33` | `#ff6a00` |

`dosblue` is a nod to `endoshell`. The accent and secondary values in `dark` follow the
house palette.

### 9.2 Rules

- **Monochrome theme.** A seventh, internal `mono` theme with no colour at all is forced when `NO_COLOR` is set, output is not a TTY, or `--plain` is given. It differentiates by bold, reverse and underline only, so status is still readable without colour.
- **Status never relies on colour alone.** Every colour has a glyph: `✔` `⬆` `⬇` `▪` `⚠` `✖`.
- **Contrast.** Every theme must keep `Fg` on `Bg` and `SelectFg` on `Select` at a contrast ratio of at least 4.5:1. A test computes it for all themes. `dark` and `light` have no `Bg` of their own, so the test checks them against `#000000` and `#ffffff`, plus `#1e1e1e` for `dark`. The values above were checked: the lowest `Fg`/`Bg` ratio is 5.6 (solarized) and the lowest selection ratio is 7.3 (dosblue).
- **Switching.** `t` cycles themes live and writes `theme` to `config.toml`. `--theme NAME` overrides for one run.

### 9.3 Enforcement

A test walks the source tree and fails if `lipgloss.Color(`, a `#rrggbb` string literal, or a raw
`\033[` escape appears in any file under `internal/tui` other than `theme.go`. The non-TUI
subcommands (`list`, `info`, `doctor`) use the colour helpers from `_factory/common.go`
(`paint`, `bold`, `red` and the rest), which already honour `NO_COLOR`.

---

## 10. Widget contract

Every widget implements one small interface, so it can be added, dropped or reordered
in `config.toml` without touching any other widget.

```go
package widgets

type Widget interface {
    ID() string                            // "clock", "gauges", ...
    Init(env Env) tea.Cmd                  // may return a first Fetch command
    Update(msg tea.Msg) (Widget, tea.Cmd)  // handles Tick, Data, Resize
    View(w, h int) string                  // must fit exactly w x h
    MinSize() (w, h int)                   // smallest it can render usefully
    Priority() int                         // lower is dropped last (section 10.2)
}

type Env struct {
    Theme    Theme
    Manifest *manifest.Manifest
    State    *state.State
    Runner   *Runner                       // the only way to run a process
    Now      func() time.Time              // injectable for tests
}
```

### 10.1 Shared ticker

There is **one** `tea.Tick`, every second, owned by the root model. It is fanned out to
widgets as a `TickMsg{Now, N}`. A widget that wants a slower cadence counts ticks
(`N % 5 == 0`) rather than starting its own timer. This keeps the update rate predictable
and means pausing the dashboard (when a form is open) is a single switch.

The dashboard **pauses** while a form, help viewer or manage screen has focus, and resumes on
return. A paused dashboard does no work at all.

### 10.2 Layout packer

Widgets are laid out in the order given by `config.toml`. The packer is a pure function and is
covered by golden-file tests.

1. Take the free area after the title bar, the category pane and the key legend.
2. Place widgets in order while each `MinSize` fits in the remaining area.
3. If something does not fit, drop the widget with the **highest** `Priority()` number first, then try again.
4. Anything dropped is simply not rendered. There is no clipping and no scrolling.

Default priorities (lower is kept longer):

| Priority | Widgets |
|---|---|
| 1 | `updates` badge, `health` summary |
| 2 | `clock`, `favs` |
| 3 | `gauges`, `recents` |
| 4 | `disks`, `totd` |
| 5 | `spark`, `tip` |

Below 80×24 no widgets are placed at all and the plain menu takes over (8.11).

### 10.3 The Runner

No widget may start a process directly. All process work goes through one `Runner`, which
enforces the plan's rule (section 5) that nothing spawns more than **once a minute**.

```go
type Runner struct{ /* cache, in-flight set, clock */ }

// Run returns the cached result if it is younger than ttl, otherwise runs argv
// (with a timeout) and caches it. Concurrent calls for the same key share one run.
func (r *Runner) Run(key string, ttl time.Duration, timeout time.Duration, argv ...string) tea.Cmd
```

- The minimum `ttl` is 60 s. A smaller value is raised, not rejected.
- Results go to `cache/health.json`, so a restart shows the last results immediately, marked with their age, instead of an empty widget.
- The **health** widget starts only after the first second of idle time (no keypress), so opening endy never feels slow.
- Only tools that pass the health-source rule (section 12, decision 7) may be run.
- `gauges` and `spark` do not use the Runner. They read the OS counters through `gopsutil`, in process, falling back to `ps` and `vm_stat` through the Runner if that fails.

### 10.4 Messages

| Message | From | Meaning |
|---|---|---|
| `TickMsg` | root | one second elapsed |
| `ResizeMsg{W, H}` | root | terminal size changed, repack |
| `DataMsg{ID, Payload}` | a `tea.Cmd` | async result for one widget |
| `ThemeMsg` | root | theme changed |
| `OpenToolMsg{Name}` | a widget | user pressed Enter on a row, root navigates to the detail screen |
| `RunMsg{Argv}` | recents widget | re-run a past command, same hand-off as the form |

### 10.5 The widgets

| ID | Min size | Source | Cadence |
|---|---|---|---|
| `clock` | 28×1 | stdlib | every tick |
| `gauges` | 30×2 | gopsutil | 2 s |
| `spark` | 30×2 | rolling buffers of 60 samples | 1 s |
| `disks` | 30×3 | `statfs` | 15 s |
| `health` | 40×2 | Runner, tools with a `health` vector | 60 s |
| `totd` | 40×3 | manifest, picked once per day | none |
| `updates` | 20×1 | `cache/releases.json` | on `update` |
| `recents` | 40×5 | `history.log` | on change |
| `favs` | 30×3 | `state.json` | on change |
| `tip` | 30×1 | manifest examples, rotating | 20 s |

### 10.6 Tests

- Each widget: `View` output at its `MinSize` and at 120×40, as golden files.
- Packer: a table test over sizes from 80×24 to 200×60, asserting no overlap and the drop order.
- Runner: a fake clock proves a second call within 60 s does not start a process, and that two concurrent calls share one.
- No widget imports `os/exec`. A test checks the import lists.

---

## 11. Error and exit-code model

| Code | Meaning |
|---|---|
| 0 | Success |
| 1 | The operation ran and found something (`endy health`, `endy doctor` with problems) |
| 2 | Usage error: unknown tool, bad flag |
| 3 | Network failure: could not reach GitHub or the manifest |
| 4 | Verification failure: checksum mismatch |
| 5 | Platform: the tool is not supported here |
| 6 | Not installed |

`endy run <tool>` is a special case: it **returns the tool's own exit code unchanged**, because
scripts depend on it (`lsdisk -w` exits 1 on findings). endy's own codes therefore apply only to
endy's own failures, and `run` documents that clearly.

Errors are written to stderr, one line, in the form `endy: <what failed> (<step>): <cause>`.
No stack traces unless `--debug`.

---

## 12. Decisions and open questions

### Decided

1. **Tagline.** No ellipsis. endy's `--version`, the README and release notes all use `From the minds of IBM Bob & Daneyand`. (`_factory/common.go` has the ellipsis form. endy does not copy that constant.)
2. **Bundle size.** "About 40" in the plan decisions and "roughly 45" in section 1 are both left alone. The real count comes from `manifest.json` in phase 2, and the plan is corrected then. Working number: 45-ish.
3. **Unverifiable assets.** Install anyway and show "not verified" in the detail screen and in `endy doctor`. The `dmg` and `app` kinds **require** a checksum and refuse without one.
4. **Go toolchain.** The Mac had Go 1.27.1 (the other Go tools in this workspace, 15 of them, use `go 1.27.1`). It was upgraded through Homebrew to **Go 1.27.5**, the current stable release. `endoTools/go.mod` uses `go 1.27.5`, so patch-level fixes are the floor. The older tools are not touched.
5. **Manifest repo allow-list.** `Validate` rejects any tool whose `repo` is not under `007Style/`. The override is `allow_repo_owners = ["..."]` in `config.toml`, and it prints a warning in `endy doctor` while set. Also enforced: every download URL must be on `https://github.com/<repo>/releases/` or `https://raw.githubusercontent.com/<repo>/` for the same `repo`.

6. **Windows installer script.** `install.ps1` ships in v1.0.0, labelled **"untested on real Windows"** in the script header (printed when it runs) and in the README. It does what `install.sh` does: download the Windows `endy`, verify the checksum, add `~/.endotools/bin` to the user PATH (asks first). It is checked by PowerShell parse tests only, since there is no Windows machine.
7. **Health widget safety.** A tool is a health source only if it has both `traits.readonly` and a `health` vector. `endy lint` enforces it, so the widget never runs a tool that can change anything.
8. **PATH order.** The installer appends `~/.endotools/bin` **after** the existing PATH, so `banner`, `cowntdown` and similar names cannot hijack system commands. The cost is that a same-named system command wins over the installed tool. `endy doctor` reports every such collision and shows the full path to run instead, and `endy run <tool>` always uses the endoTools copy.

### Open

None at present. New questions found later go here.

---

## 13. Next steps

The design is complete enough to start building. In order:

1. **Phase 1 (release the stragglers). DONE 2026-12-11.** All 11 Tier 3 shell tools now have a v1.0.0 release with the same three assets: the bare script, `<tool>-1.0.0.tar.gz` and `SHA256SUMS.txt`. Every release was downloaded back from GitHub and checked: checksums verify, the tarball has the `<tool>-1.0.0/` layout, and the script inside it is byte-identical to the standalone asset.
   - **8 new releases:** `lsports`, `lstcp`, `lsudp`, `lsme`, `lsnotme`, `lsnew`, `lsyou`, `procNow`.
   - **3 existing releases extended** with the tarball and checksums: `lswho`, `lsdup`, `dirwatch`. Their original script asset was left alone and the rebuilt script matched it byte for byte.
   - **One fix on the way:** the READMEs of `lsports`, `lstcp` and `lsudp` pointed their install URL at `main`, which does not exist (they use `master`, and the old URL returned 404). Corrected, committed and pushed.
   - **Known gaps, left as they are:** `lsnew` and `procNow` have no `LICENSE` file, so their tarballs have none. Several READMEs still use the older tagline with the trailing ellipsis (the release notes use the correct one). `lsdup` and `procNow` READMEs lack the tagline in the required form. The untracked `*-plan.md` files in these repos were not touched or committed.
   - **Facts the manifest needs:** none of the 11 accepts `-V` (the version is the first line of `-h`), so endy reads versions from the manifest. `procNow` has no parseable `OPTIONS` block and is written by hand. `lsports`, `lstcp` and `lsudp` need `"branch": "master"`.
   - The build script that produced the assets is `tmp/build-tier3.sh`. It builds from `HEAD` for new tools and from the `v1.0.0` tag for old ones. It is not part of the product.
2. **Phase 1b. DONE 2026-12-11.** `banner`, `procWatch`, `dtop`, `qrTxtGen` and `solveDaCube` are released. Each was downloaded back and verified, and the five tags sit on the repo's head commit.
   - `banner` v1.0.0: `banner-1.0.0-macos-arm64.zip`, `banner-1.0.0-macos-x86_64.zip`, `SHA256SUMS.txt`. There was no local clone, so it was cloned into `tmp/src`. Built with the Makefile's own flags and run on both architectures. **No Linux binary**: there is no Docker here, so the manifest marks `banner` as `macos: full`, `linux: none` for prebuilt installs until a Linux build exists.
   - `procWatch` v1.0.0: `procWatch-1.0.0-macos-universal.zip` (arm64 and x86_64, 22 tests pass) and `SHA256SUMS.txt`. **Not the DMG that `release.sh` makes**: that script cannot publish because of a bug (below), and a bare zip suits endy's `archive` kind better than a DMG.
   - `dtop` **v0.1.0**, `qrTxtGen` v1.0.0, `solveDaCube` v1.0.0: the wheel, the source archive and `SHA256SUMS.txt`. These are the exact files already on PyPI (hashes compared before upload). `pipx install ddtop|qrtxtgen|solveDaCube` was tested in an isolated pipx home and each gave a working command.
   - **`dtop` is 0.1.0, not 1.0.0.** The package version says so, and PyPI already has `ddtop` 0.1.0. Re-labelling it would break the PyPI match, so it ships as 0.1.0. Whether to bump it to 1.0.0 is your call, and it needs a PyPI upload.
   - **New install kind `wheel`** (sections 2.3 and 6.2) replaces the `venv` plan. These tools ship wheels, not a `requirements.txt`, and `dtop`'s package name (`ddtop`) differs from its command, so the schema now has `package`, `python` and `bin`.
   - **Bug found in `procWatch/scripts/release.sh`, not fixed:** line 86 writes `v$VERSION…`, and bash reads the bytes after `$VERSION` as part of the variable name, so the script aborts with `unbound variable` just before publishing. Fix: `${VERSION}`. I tried the fix, which exposed a second problem (an unterminated quote around line 100), so I reverted the edit and left the repo untouched. The script also overwrites a universal build with an arm64-only one.
   - **Not code-signed.** There are no signing identities on this Mac, so macOS may quarantine `banner` and `procWatch`. The release notes say how to clear it.
   - Left alone: `qrTxtGen`'s README line 3 still has the old tagline order with an ellipsis.
3. **Phase 2 (manifest and generator). DONE except `treemap`, with gaps listed.** `go test ./...` and `go vet ./...` pass.
   - **Real count: 55 tools** in `manifest/manifest.json` (42 command-line, 13 apps). This replaces the "about 40, probably 45" working number. `treemap`, `netBee`, `beeBridge` and `procMap` have no release and are not in the bundle.
   - Written: `internal/manifest` (types, `Load`, `Validate` rules 1-13, target and asset resolution, live release check), `internal/platform`, `internal/gen` (help parsers, spec reader, example splitter, catalog builder, overrides), `manifest/gen` (the generator), `manifest/catalog.json` (hand-written), and `cmd/endy` with `lint`, `list`, `info` and `version`.
   - `endy lint -live` passes against all 55 GitHub releases (every target asset exists, every asset has a digest or a listed checksum). It was also run against a deliberately broken manifest and caught all three faults, exit code 1.
   - The generator reproduces the section 3.5 dry-run numbers (115 rows, 30 hidden, 4 enums, 40 bool, 15 int) and a test pins them. A test also fails if the committed `manifest.json` is stale.
   - **Gaps:** `modes` are written for `lscert`, `lsroute`, `brewwhy`, `lsrosetta`, `lsenv`, `lsdns` and `qcrypt` but only lint-checked, not yet exercised by a form. `lsme`, `lsnotme`, `lsyou`, `lswho`, `lsdup` have no examples (their help has none). Most Tier 4 and 5 tools have no examples either. `dtop --backend`'s default is deliberately empty. Platform notes for the shell tools are taken from READMEs and were not run on Linux. `lsboot` and `lscert` are not marked read-only because their specs do not say so. No `endy` binary has been released.
4. **Phase 3 (core engine, no UI). DONE.** `go vet ./...` and `go test ./...` pass.
   - **Packages:** `internal/state` (home layout, `state.json`, `config.toml`, `history.log`), `internal/install` (extract, verify, the install pipeline, apps, remove, rollback, pin), `internal/launch` (lookup, `bin/`-first resolution, history, `Exec`/`Child`), `internal/update` (version compare, `Check`, `Due`), `internal/doctor`. `cmd/endy` gained `install [--all]`, `upgrade [-n]`, `remove`, `pin`, `unpin`, `rollback`, `run [--stay] [--script]` and `doctor [-offline]`.
   - **Tests prove the required cases:** a corrupted download names the `verify` step and leaves the old binary, state, tool folder and temp folder untouched. Zip-slip, absolute paths, symlinks and hard links in an archive are refused. A failed DMG copy still detaches and keeps the old app. Rollback swaps `current` and `previous`, so a second rollback undoes the first. `install --all` continues past a failure and prints a succeeded/failed/skipped summary. `run` keeps the tool's own exit code, and handles a path with spaces. Exit codes follow section 11.
   - **Live smoke test, scratch home, real GitHub:** `endy install --all` installed all 55 tools (43 links in `bin/`, 12 `.app` bundles), and `endy doctor` then reported "55 tools installed, all links resolve". Archive, bare, zip, wheel, DMG and app-zip kinds all worked. No volume was left mounted and no `.staging` folder was left.
   - **Design changes made while building:** (a) a wheel's venv is built in its final folder, not a staging folder, because a venv records its own path. (b) Each version folder holds `.endy-bins.json`, so rollback can relink a version whose binary path contains the version (`lsdisk-1.0.0-darwin-arm64/lsdisk`). (c) Only the current and previous versions are kept on disk. (d) `pin tool@version` is accepted only when it names the installed version, because endy cannot fetch an old release. (e) A tool the manifest no longer lists can still be removed.
   - **Gaps:** `endy update` (manifest refresh and `cache/releases.json`) is not written, so `upgrade` compares against the embedded manifest only. A killed install leaves a folder in `~/.endotools/tmp` that nothing cleans up. This happened once in the smoke test. The DMG and app paths were exercised only on arm64 macOS. Windows `Exec` and the `install.ps1` path compile but were never run. `form.Validate` and `form.Preview` move to Phase 5, where the forms are. `netPing` does not accept `-h`, so `endy run netPing -- -h` shows its error, not help (the tool's behaviour, not endy's).
5. **Phase 4 (TUI shell). DONE, with gaps.** `go vet`, `go test -race ./...` and Windows and Linux cross-builds pass.
   - **Written:** `internal/tui` (theme with the six themes plus `mono`, catalog and search, a Bubble Tea model, a job runner fed by the engine's `Event` stream, and splash, home, detail, search, help, manage, jobs and about screens). `cmd/endy` gained the real `tui.Backend`, `endy` / `endy menu` with `--plain`, `--theme`, `--no-splash` and `--stay`, the numbered plain menu, and the hand-off. `internal/state` gained `SaveTheme`, which rewrites only the `theme` line and keeps comments and other keys.
   - **Tests:** every screen is exactly 80×24 and exactly 80 columns wide. Every theme meets 4.5:1 contrast. A test fails on a colour literal outside `theme.go` and on any `os`, `os/exec` or `net` import under `internal/tui`. The job queue honours Esc (the tool in flight finishes, the rest are skipped), a failed install is shown with its step and the queue goes on, and `upgrade all` asks first and skips pinned tools. Remove and rollback ask first. A declined confirmation does nothing. The plain menu is driven by scripted input.
   - **Checked in a real terminal** (a pseudo-terminal against the real binary and the 55-tool scratch home): splash, home with the card preview, tool list, detail, search into detail, help from the tool's own `-h`, manage, run hand-off (the command is echoed, history is written, the tool runs), `t` cycling saves `theme` to `config.toml`, `--theme` does not, and the colour depth follows the terminal (256 colours by default, 24-bit with `COLORTERM=truecolor`). A 60×15 terminal, `NO_COLOR` and `--plain` all give the numbered menu with the reason printed.
   - **Decisions made while building:** (a) the menu refuses to open without a TTY and prints `endy list` / `endy info` / `endy run`, as section 7 asks. (b) Markdown marks in manifest descriptions (15 tools have them) are stripped, because the menu shows plain text. (c) `Esc` on a finished job screen and `Enter` both go back. (d) `Open` (repo, release) accepts only `https://github.com/` URLs.
   - **Gaps, all later phases:** `Enter` on a tool still runs the highlighted scenario directly. The **flag form, live command preview and `c` copy** are Phase 5, and `sudo`/destructive tools ask `y/n` until then. **No dashboard widgets** (gauges, sparklines, health, tip, recents), so the home right pane shows the tool card only (Phase 6). **Apps** use the generic install progress, not the step-by-step DMG screen of 8.10, and there is no "move the old app to the Trash" prompt: an installed app is replaced in place and the old bundle is removed (Phase 7). No mouse support. No `endy update` yet, so the update banner compares against the embedded manifest only. The About screen has no "what's new" text. Search matches name, title, summary, category and flag help; opening the form on the matched flag landed in Phase 5. The `endy` binary is not signed. Resizing the terminal below 80×24 mid-session shows the "enlarge it" text and returns to the menu when it is enlarged again, but this was only unit-tested, not tried live.
6. **Phase 5 (flag forms and hand-off). DONE, with gaps.** `gofmt`, `go vet ./...`, `go test -race ./...` and the Windows, Linux amd64 and Linux arm64 cross-builds pass. `endy lint` is clean.
   - **Written:** `internal/form` (pure, no I/O: rows, `Validate`, `Argv`, `Preview`, `Seed`, `Fit`, `Split`/`Join`), `internal/tui/formscreen.go` (the scenario list, the mode picker and the form), and in `cmd/endy` the plain-menu form, `remember` and the clipboard. `launch` gained `BuildBin`, `Request.Shown`, `StripSecrets`. `state` gained `Last`/`SetLast`, `LastMode` and `Mask`. `tui.Backend` gained `Copy`, and `tui.Run` gained `Mode` and `Bin`.
   - **Behaviour:** Enter on a scenario opens the form, filled from the scenario's `argv`. A tool with several modes asks which one first. The form shows bools first, then value flags in manifest order, then positionals. It shows the command live, `✔ valid` or the first error, and the focused row's full help. A bad value blocks Run, moves the cursor to that row and says why. `sudo` and `destructive` tools ask `y/n` with the final command printed. Ctrl+Y (or `c` on a bool row) copies the command. A search hit on a flag opens the form with that flag focused. "Last time" is the first scenario when `remember_flags` is on.
   - **Tests prove:** every one of the 100 manifest examples fills its form and gives back the same command (modes included). Every mode of every tool builds on all three platforms and runs once its required rows are filled. Every flag accepts a sample of its kind. Validation is table-tested for each kind (int, port, pid, duration, enum, path, host), `min`/`max`, `requires`, `conflicts`, and a mode's `required`. A path with spaces and a value with quotes survive to the shell line. A secret is masked on screen, in the preview, in the copied command, in the `$` echo, in `history.log` and in `state.json`, while the tool still receives the real value. Every form screen is exactly 80×24.
   - **Checked in a real terminal** (a pseudo-terminal, the real binary, the 55-tool scratch home): `lsdisk` scenario to form to Run (`$ lsdisk -w -full 70`, then real output); `qcrypt` mode picker, then the password row shows `•••••••••` and runs `qencrypt -p ••• tmp/qc/note.txt` (the tool rejected a 9-character password, which is the tool's own rule); Decrypt runs `qdecrypt`; the plain menu asks `-full PCT [90]:` one row at a time and prints `Command:` and `Run? [Y/n]`.
   - **Design changes made while building:** (a) the form is chosen by `Fit`, which tries every mode and picks the one that explains the whole `argv`, so an example never needs a mode name. (b) `lscert`'s `HOST` was not variadic although the tool takes several hosts; the round-trip test found it. Fixed in `catalog.json`. (c) The "variadic arg must be last" lint now applies per mode, because `lscert` has one variadic arg in each of two modes. (d) `qcrypt -p` is marked `secret` in `manifest/overrides/qcrypt.json`. (e) A secret is found from the manifest at launch time, so `endy run` masks it too, not only the menu. (f) `state.json` keeps `last_mode` beside `last_args`. (g) An app has no scenarios and Enter opens it. (h) `Run{Bin}` is checked against the tool's own `install.bins`, so a manifest cannot make endy run an arbitrary command.
   - **Gaps:** `Hit.Flag` focus is covered by a test, but I did not drive it in a real terminal. Clipboard copy was tested with a fake. I did not run `pbcopy` from the pty. `xclip`, `wl-copy` and `clip` are untested. A flag a tool takes as `-flag=value` is not handled, because the manifest's rule is "always a separate argv element". `float` and `host` get light checks only. The form does not offer file-path completion. The `Last time` scenario of a tool whose manifest changed drops the tokens it cannot place and says so. An empty `last_args` entry is never offered. There is no `endy history` command yet, so `history.log` is only for `tail`.
7. **Adding tools later. DONE (between Phase 5 and 6).** A new tool is one file, `manifest/catalog.d/<name>.json`, written by `go run ./manifest/gen -new NAME -title "..." -category CAT`, then `go run ./manifest/gen` and `endy lint`. No Go code changes. The generator reads `catalog.json` and then every file in `catalog.d`, rejects a duplicate name, a file name that differs from the entry's name, and unknown keys. The steps are in `docs/adding-a-tool.md`. Gaps: a new tool still needs a new endy release to reach users, because the manifest is embedded in the binary (a downloaded manifest is not built). A tool with no `_factory` spec needs its `-h` text saved under `manifest/help/`, and the flag parser may need `manifest/overrides/` fixes.
8. **Phase 6 onward** as in plan section 9.

---

> *From the minds of IBM Bob & Daneyand*
