# endoTools

[![Release](https://img.shields.io/github/v/release/007Style/endoTools?color=brightgreen&label=release)](https://github.com/007Style/endoTools/releases)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![Platforms](https://img.shields.io/badge/platform-macOS%20|%20Linux%20|%20Windows-lightgrey.svg)](#platforms)
[![Go Version](https://img.shields.io/badge/go-1.27.5-blue.svg)](go.mod)

**endoTools** is a versioned bundle of Daneyand's command-line tools and system utilities, installed and upgraded as a unified package or one tool at a time.

Inside the package sits **`endy`**, the SMIT / SMITTY of the modern terminal: a colorful, arrow-key driven text menu where you can browse every tool, read what it does, fill in its flags on a live interactive form, preview the exact shell command, and run it. When you press Enter, `endy` cleanly restores the terminal and drops back to your shell prompt to run the command, exactly as if you had typed it.

```text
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

---

## Features

- **Launcher, not a wrapper:** Tools remain standalone and keep working without endy.
- **SMIT workflow:** Interactive flag forms, enum pickers, real-time command preview with shell quoting, and secret masking (`•••`).
- **One-key actions:** `i` to install, `u` to upgrade, `p` to pin version, `b` to rollback, `f` to favourite, `d` to remove, `o`/`r` to open GitHub repository or release.
- **Live dashboard:** Real-time CPU & memory gauges, disk fullness, activity sparklines, rotating tip ticker, and tool of the day.
- **Search:** `/` fuzzy-searches across tool names, titles, summaries, categories, and flag descriptions.
- **Apps management:** macOS menu-bar and GUI apps (`.app` / `.dmg`) listed, verified, installed into `/Applications`, and launched.
- **Theme support:** 6 built-in color themes (`dark`, `light`, `solarized`, `dosblue`, `matrix`, `amber`) plus `--plain` and `mono` monochrome fallback.
- **Pure Go static binary:** Zero runtime dependencies, cross-compiled for macOS, Linux, and Windows.

---

## Installation

### One-line installer (macOS & Linux)

```bash
curl -fsSL https://raw.githubusercontent.com/007Style/endoTools/main/scripts/install.sh | bash
```

### Windows (PowerShell)

```powershell
iwr -useb https://raw.githubusercontent.com/007Style/endoTools/main/scripts/install.ps1 | iex
```

### Manual Download

Prebuilt binary archives are available on the [Releases](https://github.com/007Style/endoTools/releases) page:

| Platform | Architecture | Archive |
|---|---|---|
| macOS | Apple Silicon (arm64) | `endy-1.0.0-darwin-arm64.tar.gz` |
| macOS | Intel (x86_64) | `endy-1.0.0-darwin-amd64.tar.gz` |
| Linux | x86_64 | `endy-1.0.0-linux-amd64.tar.gz` |
| Linux | ARM64 | `endy-1.0.0-linux-arm64.tar.gz` |
| Windows | x86_64 | `endy-1.0.0-windows-amd64.zip` |

---

## Usage

### Interactive Menu

```bash
# Launch interactive TUI menu
endy

# Launch with a specific theme
endy --theme dosblue

# Plain text numbered menu fallback (for dumb terminals, slow SSH, or screen readers)
endy --plain
```

### Command-Line Engine

Every operation in the menu is also available as a fast, scriptable command-line tool:

```bash
# List all available tools and categories
endy list

# Detailed information about a specific tool
endy info lsdisk

# Install specific tools or all tools
endy install lsdisk lscert
endy install --all

# Upgrade tools
endy upgrade
endy upgrade lsdisk

# Pin and rollback versions
endy pin lsdisk@1.0.0
endy rollback lsdisk

# Run tool through manifest without opening the menu
endy run lsdisk -- -w

# Check system health, links, and configuration
endy doctor
```

---

## Key Bindings

| Key | Action |
|---|---|
| `↑` `↓` / `j` `k` | Navigate categories, tools, and options |
| `Enter` | Open selected category, tool, form, or execute command |
| `Esc` / `q` | Go back or quit |
| `/` | Search tools and flags |
| `f` | Toggle favorite status |
| `i` | Install selected tool |
| `u` | Upgrade selected tool (or upgrade all) |
| `p` | Pin or unpin tool version |
| `b` | Rollback tool to previous installed version |
| `d` | Remove / uninstall tool |
| `t` | Cycle color themes |
| `h` | View tool help / man-page viewer |
| `o` / `r` | Open GitHub repository / release page in browser |
| `m` | Open Manage screen |
| `?` | About screen and release information |

---

## Layout

```text
~/.endotools/
  bin/          <- symlinks to active tool versions (add to PATH)
  tools/        <- installed versioned payloads
  manifest.json <- cached tool manifest
  state.json    <- installed versions, pins, favorites, last run parameters
  config.toml   <- theme, splash screen, and preferences
  history.log   <- audit log of tool runs
```

---

## Platforms

- **macOS (arm64, amd64):** Fully supported and tested live.
- **Linux (amd64, arm64):** Cross-compiled and fixture-tested.
- **Windows (amd64):** Cross-compiled and fixture-tested.

---

> *From the minds of IBM Bob & Daneyand*
