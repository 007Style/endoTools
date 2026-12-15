# endoTools — Plan

## Overview

**endoTools** is a versioned bundle of Daneyand's best command-line tools, installed and
upgraded as one package or one tool at a time.

**endy** is the front-end inside it. It is the SMIT / SMITTY of the package: a colourful,
arrow-key driven text menu where you browse every tool, read what it does, fill in its flags
on a form, and press Enter. endy then leaves the menu, drops back to your shell prompt and runs
the command, exactly as if you had typed it.

| Name | What it is |
|---|---|
| `endoTools` | The package: manifest, bundle releases, installer, docs |
| `endy` | The terminal menu and manager (one Go binary) |
| `endoshell` | Existing, separate Rust file manager. Bundled as a tool, not merged |

**Tech stack:** Go 1.27, Bubble Tea 1.3.11 + Lip Gloss 1.1.1 + Bubbles 1.0.1 (all verified to
fetch from the module proxy on this machine).
**Platforms:** macOS (arm64, amd64) tested live. Linux and Windows are cross-compiled and
fixture-tested only. READMEs must say so.
**Repo:** `/Users/daneyand/Documents/Bob/endoTools`, GitHub `007Style/endoTools`.

### Design principles
- **The menu is a launcher, not a wrapper.** Tools stay standalone and keep working without endy.
- **Soft links to the originals.** Every tool entry points at its own repo and release. endoTools stores no copies of tool source.
- **One manifest drives everything.** Menu, forms, installer, updater and docs all read `manifest.json`.
- **Never hand-edit a tool's metadata twice.** The manifest is generated from each tool's `_factory/specs/<tool>.json` where one exists.
- **Hand off, don't embed.** endy restores the terminal, then `exec`s the tool, so output, pagers, colours and Ctrl-C all behave normally.
- **Honest about platforms.** A tool that does not run on this OS is **hidden** from the menu and from `endy list`. `endy info <tool>` still explains which platforms it supports.

---

## 1. Tool inventory

101 public repos were surveyed. Candidates are grouped into tiers.

### Tier 1 — Core (Go, `ls*` family). Ship in v1.0.0 of the bundle

All v1.0.0, six platform archives plus `SHA256SUMS.txt`, checksum-verified, tagline present.

| Tool | Does |
|---|---|
| `lsawake` | What is keeping this machine awake |
| `lsperm` | Permissions and ACL explainer |
| `lslimit` | Resource limits per process |
| `lsrosetta` | Rosetta / architecture of running processes |
| `lsunix` | Unix-domain sockets |
| `lssign` | Code-signing inspector |
| `lscron` | Every scheduled job in one list |
| `lsboot` | Boot and startup items |
| `lskeys` | SSH / key inventory |
| `lsrepos` | Local git repo status |
| `brewwhy` | Why a Homebrew package is installed |
| `cachehog` | What is eating cache space |
| `lsroute` | Routing table, explained |
| `lscert` | Certificate inspector |
| `lsdisk` | Disks, space, inodes, health |

### Tier 2 — Core shell tools (v1.0.0 with tarball assets)

`lsfd` (open files per process), `lsenv` (process environment and diff), `lsdns` (DNS inspector).
Tarball layout is `<tool>-1.0.0/{LICENSE,README.md,<tool>}`.

### Tier 3 — Shell tools (v1.0.0 released 2026-12-11, script + tarball + checksums)

`lsports`, `lstcp`, `lsudp`, `lsme`, `lsnotme`, `lsnew`, `lsyou`, `lswho`, `lsdup`,
`procNow`, `dirwatch`.

`lsports`, `lstcp` and `lsudp` use the `master` branch, the rest use `main`.
Each now has a v1.0.0 release with three assets (script, `<tool>-1.0.0.tar.gz`, `SHA256SUMS.txt`),
so every tool installs the same way. Details are in the design doc, section 13.

### Tier 4 — Dashboards and system tools

| Tool | Lang | State | Notes |
|---|---|---|---|
| `pulse` | Swift | v1.0.0 zip | macOS only |
| `procTree` | Swift | v1.0.0 zip | macOS only |
| `netPing` | C++ | v1.0.0 tar.gz | macOS arm64 only |
| `gitPulse` | Python | v1.0.0 zip | ships `install.sh` |
| `piKill` | Go | v1.2 | linux/macos/windows |
| `dtop` | Python | v0.1.0 wheel + sdist (PyPI `ddtop`) | released 2026-12-11 |
| `procWatch` | Swift | v1.0.0 universal zip | released 2026-12-11, macOS only |
| `endoshell` | Rust | v1.0.0 | Linux x86_64 and all macOS |

### Tier 5 — Utilities and fun

`qcrypt` (C), `qrTxtGen` (Python, v1.0.0 wheel), `banner` (C, v1.0.0 macOS zips), `cowntdown` (C),
`solveDaCube` (Python, v1.0.0 wheel), `PPC2ARM` (Python), `treemap` (Rust, local only).

### Tier 6 — GUI apps (listed, launched, not installed by default)

Menu-bar and windowed apps shipped as DMGs: `beeMon`, `diskPulse`, `portWatch`, `memSnap`,
`clipVault`, `beeKey`, `netBee`, `nBeeMon`, `honeydue-cal-sync`, `beeBridge`, `beeTerm`,
`procThumper`, `solarView`, plus `piKillView` (Fyne) and `procMap` (web UI).

**Decision:** a separate **Apps** section. endy can:
- show description and screenshot link
- check whether it is installed (`/Applications/<name>.app`)
- download the DMG, mount it, copy the app to `/Applications` and launch it, or `open -a <name>` if already installed

Each install step needs a confirmation. They are macOS only and are hidden on other platforms.

### Portability note for Python tools
`dtop`, `qrTxtGen`, `solveDaCube`, `gitPulse` and `PPC2ARM` are Python, so they need a Python 3
interpreter on the target machine, unlike the Go tools. The `install` entry for these (kind `wheel`, see the design doc) uses an
isolated virtualenv under `~/.endotools/tools/<name>/` (no system packages touched), and
`endy doctor` reports a missing or too-old Python instead of failing mid-install. If Python
portability proves painful, the fallback is porting the smallest of them to Go. That is a
separate decision and is not part of this plan.

### Not included
Private repos (honeyDue-Flow, acorn*, lilyWorld, iLilyWorld, inferenceStack, moo-plus-plus),
legacy Java (`CODE/`, MaRTIni-*, EBDIC, UTF8), games (DepthsOfMalachar, spacePirates, vertexWorld,
pong-game), slide decks, personal sites, AI chat apps.

### Proposed v1.0.0 bundle
Tiers 1 + 2 + 3 + `piKill`, `gitPulse`, `pulse`, `procTree`, `endoshell`, `qcrypt`, `netPing`,
`cowntdown`, plus `dtop`, `qrTxtGen`, `banner`, `procWatch` and `solveDaCube`, with the Apps section
for Tier 6. Roughly 45 entries. The five tools that had no release got one in phase 1b, so nothing is deferred.

---

## 2. Manifest

One file, `manifest.json`, embedded in the endy binary and also published as a release asset
so `endy update` can fetch a newer one without a new endy.

```json
{
  "bundle": "1.0.0",
  "tools": [
    {
      "name": "lsdisk",
      "title": "Disk space and health",
      "category": "Storage",
      "emoji": "💽",
      "summary": "Every mounted disk: how full, how busy, what is about to go wrong",
      "lang": "go",
      "repo": "007Style/lsdisk",
      "version": "1.0.0",
      "platforms": {"macos": "full", "linux": "full", "windows": "partial"},
      "install": {
        "kind": "archive",
        "asset": "lsdisk-{version}-{os}-{arch}.tar.gz",
        "checksums": "SHA256SUMS.txt",
        "bin": "lsdisk"
      },
      "usage": "lsdisk [-a] [-w] [-full PCT] [-io SECONDS] [-c TEXT] [-v]",
      "flags": [
        {"flag": "-a", "kind": "bool",   "help": "Include system, virtual and hidden mounts"},
        {"flag": "-full", "kind": "int", "arg": "PCT", "help": "Warn above this fullness"},
        {"flag": "-c", "kind": "string", "arg": "TEXT", "help": "Filter by text"}
      ],
      "examples": [["Is anything about to fill up?", "lsdisk -w"]]
    }
  ]
}
```

### Install kinds
Release asset naming is not consistent across older and newer repos, so naming is declared
per tool instead of guessed.

| `install.kind` | Used by | How |
|---|---|---|
| `archive` | gitPulse, procTree, Go tools, lsfd/lsenv/lsdns, Tier 3 shell tarballs, endoshell, pulse, procTree, qcrypt, cowntdown, netPing, banner, procWatch | download, verify SHA-256, extract `bins` (tar or zip by extension) |
| `bare` | Tier 3 shell tools (the release asset is the script), piKill, piKillView | the asset is the executable |
| `wheel` | dtop, qrTxtGen, solveDaCube | venv + pip install the release wheel |
| `app` | PPC2ARM | unzip a `.app` |
| `dmg` | Tier 6 apps | download, mount, copy `.app` to `/Applications`, unmount, launch |

### Where the manifest comes from
- **Go tools:** a generator reads `_factory/specs/<tool>.json` (`usage`, `flags`, `scenarios`, `platforms`, `summary`) and adds repo and release details.
- **Shell tools:** the flag list is parsed from the `OPTIONS` block of `<tool> -h`. The result is reviewed by hand and committed. Parsing happens at build time, not at runtime.
- **Everything else:** written by hand once.

A `manifest.json` check (`endy lint`) fails the build if a tool has no description, no repo, or
an asset name that does not resolve on GitHub.

---

## 3. Install, upgrade and "soft links"

### Layout
```
~/.endotools/
  bin/          <- put this on PATH (symlinks to the active versions)
  tools/<name>/<version>/...   installed payloads
  manifest.json                cached manifest
  state.json                   installed versions, favourites, recents, last update check
  config.toml                  theme, install prefix, flags remembered per tool
```

`bin/<tool>` is a symlink into `tools/<tool>/<version>/`. Upgrading swaps the link, so a
rollback is one command and a failed download never breaks a working tool.

### Soft links to original repos
- Every tool entry carries its `repo`. In the menu, `o` opens the repo, `r` opens the release page.
- "Refresh" compares `manifest.json` against the latest GitHub release of each repo (`gh` if present, plain HTTPS API if not).
- endy shows an **update badge** per tool, and a bundle-level banner as soon as **any one** tool has an update (threshold = 1, configurable in `config.toml`). The banner offers "Upgrade all".
- A refresh rewrites only the manifest. Nothing is installed until you confirm.

### Modes
| Command | Behaviour |
|---|---|
| `endy` | Open the menu |
| `endy install lsdisk lscert` | Install named tools |
| `endy install --all` | Install every tool supported on this platform |
| `endy upgrade [tool]` | Upgrade one tool, or everything with updates |
| `endy pin lsdisk@1.0.0` | Hold a tool at a version |
| `endy rollback lsdisk` | Switch back to the previous version |
| `endy remove lsdisk` | Uninstall |
| `endy update` | Refresh the manifest and check for newer releases |
| `endy doctor` | Check PATH, missing tools, broken links, checksum mismatches, platform support |
| `endy run lsdisk -- -w` | Non-interactive run through the manifest |
| `endy list` / `endy info lsdisk` | Plain text, scriptable output |
| `endy completion zsh\|bash\|fish` | Shell completions generated from the manifest |

### Distribution
Thin, on-demand install only. There is no offline bundle containing every tool.

1. **One-line installer:** `curl -fsSL .../install.sh | sh` downloads the right `endy` for the OS and arch, verifies the checksum, and adds `~/.endotools/bin` to PATH (asks first). On Windows, `install.ps1` does the same.
2. **endy release archives:** `endy-<version>-<os>-<arch>.tar.gz` (`.zip` on Windows) with `SHA256SUMS.txt`. Each contains only endy and the embedded manifest.
3. **Install all tools:** a menu entry (and `endy install --all`) that fetches every tool supported on this platform, one after another, with a progress bar and a final summary of what succeeded, failed or was skipped.
4. **Homebrew tap** (later): `brew install 007Style/tap/endotools`.

---

## 4. endy — the interface

### The SMIT model
| SMIT | endy |
|---|---|
| Menu of menus | Category → Tool |
| Dialog screen with fields | Flag form for the selected tool |
| F4 list / pick | Picker for enums, files, PIDs, interfaces |
| F6 Show command | Live "command preview" line, always visible |
| Enter: run | Leave the menu, run in the shell, return a prompt |
| F3 cancel / back | Esc |
| `smit.log` / `smit.script` | `~/.endotools/history.log`, and `endy --script` prints the command instead of running it |

Showing the exact command before running it is the single most useful SMIT habit, so it is
always on screen.

### Screens
1. **Splash** (0.8 s, any key skips): ASCII-art logo, bundle version, update count.
2. **Home:** category list on the left, details on the right, widgets along the top and bottom (section 5).
3. **Category list:** Network, Processes, Storage, Security, Scheduling, Dev, Utilities, Fun, Apps.
4. **Tool detail:** title, description, platform support, version, installed or not, usage, scenario examples from the spec, link to the repo.
5. **Flag form:** one row per flag.
   - `bool` becomes a checkbox, `int` and `string` become text inputs with the arg name as placeholder, `enum` becomes a picker.
   - Positional arguments (`TARGET`, `PORT`) are rows too.
   - Validation runs before Run is enabled (a numeric field must be a number, a required field must be filled).
   - The command preview updates on every keystroke, with correct shell quoting.
6. **Help viewer:** the tool's own `-h` output in a scrollable pane, with search.
7. **Run:** see below.
8. **Manage:** install, upgrade, pin, remove, with a progress bar. Includes a prominent **Install all tools** action.
9. **Search:** `/` fuzzy-searches names, summaries and flags ("which tool shows open ports?").
10. **About / What's new:** bundle and per-tool release notes.

### Keys
`↑ ↓` move, `← →` / `Tab` switch pane or field, `Enter` open or run, `Esc` back, `/` search,
`?` help, `f` favourite, `i` install, `u` upgrade, `o` open repo, `c` copy the command,
`t` cycle theme, `q` quit, mouse supported.

### The hand-off
1. Bubble Tea releases the terminal (alt screen off, raw mode off, cursor restored).
2. endy prints the command line it is about to run, in a dim colour.
3. `syscall.Exec` replaces the endy process with the tool. Exit codes, pipes and Ctrl-C then work natively.
4. On Windows (no `exec`) it runs the child and forwards the exit code.
5. Optional: `endy --stay` re-opens the menu after the tool finishes ("press Enter to return to endy"). This suits interactive exploration and is off by default, because the stated goal is to land on a shell prompt.

The command is appended to history before exec, so it cannot be lost.

### Flag-form behaviour worth getting right
- Values you used last time are remembered per tool.
- Commands that need `sudo` are marked, and the preview shows it.
- Long-running tools (`-io 5`, watch modes) are marked so you are not surprised.
- Destructive tools get a confirmation line that shows the final command. Most of the family is read-only, and that fact is displayed as a badge.

---

## 5. Widgets and gadgets

The home screen is a dashboard, not a bare list. All widgets refresh on a ticker, and each one
is a small self-contained Bubble Tea component so they can be added or dropped independently.

| Widget | Shows | Source |
|---|---|---|
| **Clock + uptime** | Time, host, uptime | stdlib |
| **CPU / memory gauges** | Live bars with colour thresholds (green, amber, red) | gopsutil, or `ps` / `vm_stat` fallbacks |
| **Sparkline strip** | Last 60 s of CPU, network in/out, disk I/O | rolling buffers |
| **Disk fullness bars** | Mounted volumes, warning colouring like `lsdisk` | `statfs` |
| **Health summary** | "3 things need attention", from tools run in `-w` mode (`lsdisk -w`, `lscert`, `lscron`) with a click-through to the tool | background runs, 1 min cache |
| **Tool of the day** | A random tool with its one-liner and an example | manifest |
| **Try something new** | A tool you have never run, from history | history + manifest |
| **Update badge** | `⬆ 3 updates` and per-tool markers | `endy update` |
| **Recent runs** | Last 5 commands, Enter to re-run | history |
| **Favourites** | Pinned tools, one key each (1–9) | state |
| **Tip ticker** | Rotating one-line tips from the READMEs | manifest scenarios |
| **Rainbow title bar** | Animated gradient on the logo | Lip Gloss |
| **Theme switcher** | Dark, Light, Solarized, DOS Blue (a nod to endoshell), Matrix, Amber CRT | config |

Rules for the dashboard:
- **Terminal size aware.** Under 80×24 it falls back to a plain menu. Widgets are added as space allows.
- **No colour** if `NO_COLOR` is set or output is not a TTY. `--plain` gives the same menu in monochrome.
- **Cheap.** Widgets must not spawn a process more often than once a minute, and the health summary is off until the first idle second.
- **Fun is allowed.** An opt-in easter egg screen (`endy --party`) is fine. It must never slow the normal path.

---

## 6. Graphical tools

Decision: **list and launch, don't embed.**
- GUI apps (Tier 6) appear in an **Apps** category with a "GUI" badge.
- If the app is not installed, Enter offers to **install it**: download the DMG, verify its checksum where the release provides one, mount it, copy the `.app` to `/Applications`, unmount, and launch it. Each step is shown and can be cancelled. macOS may still show its own first-launch Gatekeeper prompt for apps that are not notarised, and endy says so rather than hiding it.
- If it is installed, Enter launches it (`open -a`).
- Apps are **macOS only and hidden elsewhere**.
- Terminal-only environments (SSH sessions, no `$DISPLAY` on Linux) hide the apps automatically.
- `piKillView` (Fyne) is the exception: it has binaries for all three platforms, so it installs like any other tool and launches detached.
- `procMap` starts its local server and opens the browser. endy shows the URL.

---

## 7. Additional ideas

### Included in v1.0.0 (cheap, high value)
- **Search and favourites**, **recent runs**, **command history**, **command preview and copy**.
- **`endy doctor`.**
- **Shell completions** generated from the manifest.
- **`endy run`** non-interactive mode, so scripts can call tools by manifest name.
- **Themes**, including a DOS Blue theme that matches `endoshell`.
- **Per-tool "Examples" menu:** pick a real scenario ("The disk has space but I get No space left on device") and endy fills the form. Content comes straight from the `scenarios` already written for the READMEs.
- **Man-page-style help viewer.**

### v1.1
- **Saved recipes:** name a combination (`lsdisk -w && lscert -w`) and run it from the menu. This is SMIT's "script" idea made reusable.
- **Combined health report:** `endy health` runs every read-only checker with `-w` and prints one summary, with a non-zero exit for cron.
- **Release notes viewer** per tool (rendered from GitHub release bodies).
- **Tools-you-haven't-tried** suggestions weighted by category.
- **Homebrew tap.**

### Later, if wanted
- **Remote mode** (`endy --host box`) that runs the same menu over ssh.
- **Plugin manifests:** let other people drop a tool JSON into `~/.endotools/plugins/`.
- **Export:** `endy export` writes a README table of installed tools and versions.
- **Telemetry:** none. Do not add any.

---

## 8. Architecture

```
endoTools/
  go.mod
  cmd/endy/main.go            flag parsing, subcommands
  internal/
    manifest/                 load, validate, embed manifest.json
    install/                  download, checksum, extract, link, rollback
    update/                   GitHub release checks, update counting
    platform/                 os/arch detection, tool availability
    launch/                   build command line, quoting, exec hand-off
    history/                  log of runs, favourites, state.json
    tui/
      app.go                  root model, screen router
      theme.go                themes (a DS-style token set, no hard-coded colours)
      screens/                splash, home, category, detail, form, help, manage, search, about
      widgets/                gauges, sparklines, clock, totd, updates, recents, favourites
    form/                     flag kinds, validation, preview builder
  manifest/
    manifest.json             generated, committed
    gen/                      generator from _factory/specs/*.json
  scripts/
    build.sh                  cross-compile endy (reuses _factory/build.sh patterns)
    release.sh                build and checksum per-platform endy archives
    install.sh                the one-line installer
  docs/  README.md  LICENSE
```

- Follows house style: `set -euo pipefail` in scripts, `parse`, `run`, `have`, `die` helpers copied from `_factory/common.go` for the non-TUI subcommands, and a single theme struct so no colour is hard-coded.
- `common.go` provides `parse`, `run`, `have`, `die`, `table`, `human`, `trunc` and colour helpers, which `endy list`, `info` and `doctor` reuse unchanged.
- All state-changing code (install, remove, link) is separate from the TUI, so every operation is available as a plain subcommand and is testable without a terminal.

### Testing
- Unit tests: manifest validation, asset-name templating, command-line quoting, flag validation, version comparison, checksum verification, update counting.
- Fixture tests: a fake GitHub release server (`httptest`) for install, upgrade, rollback and pin, including a corrupted download that must leave the old version intact.
- TUI tests: Bubble Tea model `Update` driven with key messages, and golden-file `View` output at 80×24 and 120×40.
- Hand-off test: exec of a stub script, checking arguments, exit code and that the terminal is restored.
- Live checks on this Mac only: install real releases, run every Tier 1 tool through endy, and confirm `endy doctor` is clean.
- Linux and Windows: cross-compile plus fixture tests, stated as such in the README.

---

## 9. Build plan

| # | Phase | Outcome |
|---|---|---|
| 0 | **Plan agreed** | This document, open questions answered |
| 1 | **Release the stragglers** ✅ done 2026-12-11 | Tier 3 shell tools got v1.0.0 releases (script, tarball, checksums) so every tool installs uniformly |
| 1b | **Release the unreleased tools** ✅ done 2026-12-11 (`dtop` shipped as 0.1.0) | Immediately after phase 1: `dtop`, `qrTxtGen`, `banner`, `procWatch`, `solveDaCube` (and `treemap`, `PPC2x86` if wanted) get v1.0.0 releases and join the bundle |
| 2 | **Manifest and generator** | `manifest.json` for the full bundle, `endy lint` passes against live GitHub assets |
| 3 | **Core engine, no UI** | `endy install / upgrade / remove / pin / rollback / doctor / list / info / run`, fully tested. **Done**; see design section 13 |
| 4 | **TUI shell** ✅ done; see design section 13 | Splash, home, category, detail, theme system, search |
| 5 | **Flag forms and hand-off** ✅ done; see design section 13 | Forms from manifest, live preview, exec hand-off, history |
| 6 | **Widgets** | Gauges, sparklines, health summary, tool of the day, updates, recents, favourites |
| 7 | **Apps section** | GUI listing, launch, DMG download, mount, copy to `/Applications`, and launch |
| 8 | **Packaging** | `install.sh`, per-platform `endy` archives, checksums |
| 9 | **Docs and release** | Verbose README with badges and a download badge, honest platform notes, tagline, GitHub release with all assets |

The design phase happens after this plan is agreed and before phase 2, covering screen mockups
(ASCII) for each screen and the final manifest schema.

---

## 10. Decisions (agreed with Daneyand)

1. **Bundle contents.** The proposed list (about 40 tools) is approved.
2. **Tier 3 releases.** Cut v1.0.0 releases for the 11 shell tools first (phase 1), then **immediately release the remaining unreleased tools** (`dtop`, `qrTxtGen`, `banner`, `procWatch`, `solveDaCube`) and add them to the bundle (phase 1b). They are no longer deferred to 1.1.
3. **Apps section.** endy downloads the DMG, mounts it, copies the app to `/Applications`, and launches it. It does not just list and launch.
4. **macOS-only tools on other platforms.** **Hidden**, not greyed out.
5. **Install style.** **Thin, on-demand install only.** No offline bundle that contains every tool. The menu has an **Install all tools** action that runs the same thin install for every tool supported on this platform.
6. **Run behaviour.** Default: endy exits and the tool runs in the normal terminal, so you land on the shell prompt afterwards. `--stay` is an opt-in that returns to the menu.
7. **Update threshold.** **Any single pending update (1)** raises the bundle banner.
8. **Repo.** New public repo `007Style/endoTools`, with endy inside it.
9. **Language.** **Go**, because endy must be portable: one static binary per platform, cross-compiled from one machine, with no runtime to install.

---

> *From the minds of IBM Bob & Daneyand*
