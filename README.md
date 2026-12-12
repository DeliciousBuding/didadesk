<p align="center">
  <img src="assets/icon.svg" alt="DidaDesk" width="88">
</p>

<h1 align="center">DidaDesk</h1>

<p align="center">
  <b>Minimal, GPU-rendered native desktop task companion for <a href="https://dida365.com">Dida365</a> / <a href="https://ticktick.com">TickTick</a></b><br>
  Built with <a href="https://github.com/egoist/mygo">MyGo 0.11.1</a> native UI and powered by <a href="https://github.com/DeliciousBuding/dida-cli">DidaCLI</a>.
</p>

<p align="center">
  <a href="LICENSE"><img alt="License: MIT" src="https://img.shields.io/badge/License-MIT-blue?style=flat-square"></a>
  <img alt="Go 1.27+" src="https://img.shields.io/badge/Go-1.27+-00ADD8?style=flat-square&logo=go&logoColor=white">
  <a href="https://github.com/DeliciousBuding/didadesk/actions/workflows/ci.yml"><img alt="CI" src="https://img.shields.io/github/actions/workflow/status/DeliciousBuding/didadesk/ci.yml?branch=main&label=ci&style=flat-square&logo=github-actions"></a>
  <a href="https://github.com/DeliciousBuding/didadesk/releases"><img alt="Releases" src="https://img.shields.io/github/v/release/DeliciousBuding/didadesk?include_prereleases&style=flat-square&logo=github"></a>
</p>

<p align="center">
  <b>English</b> ·
  <a href="README.zh-CN.md">简体中文</a> ·
  <a href="docs/release.md">Install &amp; Verify</a> ·
  <a href="docs/architecture.md">Architecture</a> ·
  <a href="docs/privacy-security.md">Privacy &amp; Security</a> ·
  <a href="FEATURE_MAP.md">Feature Map</a>
</p>

<p align="center">
  <img src="docs/images/didadesk-showcase.jpg" alt="DidaDesk native dark workspace rendered with synthetic mock data" width="860">
</p>

---

## Why DidaDesk

- **Native GPU UI, Zero Electron**: Built purely in Go with [MyGo 0.11.1](https://github.com/egoist/mygo) (Direct3D 11 on Windows, Metal on macOS, OpenGL on Linux). Instant startup, low memory footprint, native dark/light DWM & vibrancy framing, and zero bundled Chromium.
- **Shared Core with CLI & AI Agents**: Reuses [DidaCLI](https://github.com/DeliciousBuding/dida-cli)'s stable `--json` envelope instead of duplicating Dida365 HTTP/Cookie/OAuth code. Your desktop app, terminal scripts, and coding agents operate on the exact same protocol boundary.
- **First-Class Single-Occurrence Recurring Reschedule**: Clearly separates **"Only this cycle" (`--occurrence`)** from **"Whole series"**, with **Dry-Run plan preview** and three-layer **fail-closed** guards (automatically disabling single-cycle mode with an explanation for unsupported rules like `ERULE` forgetting-curve or `repeatFrom=2`).
- **Global Quick-Capture Launcher & Keyboard-First Flow**: System tray + global hotkey (`Alt+Shift+Space`) Liquid Glass quick-capture panel, `Ctrl/Cmd+K` Command Palette (`+ title` capture, view/list switching, fuzzy task jump), keyed virtual task list, native `DateInput`/`TimeInput`/`Calendar`, `TokenField` tag chips, resizable `Split` pane, and Markdown note preview.
- **Strict Local Privacy & Isolation**: Never reads raw files in `~/.dida-cli/`, runs `dida` with an allowlisted environment, partitions offline cache per `--dida-config-dir`, supports `--no-cache` in-memory mode + one-click cache wipe, blocks `--screenshot` outside `--mock`, and enforces Ed25519-signed updates.

<details>
<summary>More screenshots (Light mode, Single-Occurrence Dry-Run Reschedule, Command Palette &amp; Quick-Capture Launcher)</summary>

| Light Workspace | Single-Occurrence Reschedule (Dry-Run) |
| --- | --- |
| ![Light Mode](docs/images/main-light.png) | ![Reschedule Dialog](docs/images/reschedule-single-occurrence-dark.png) |

| Command Palette (`Ctrl/Cmd+K`) | Global Quick-Capture Launcher (`Alt+Shift+Space`) |
| --- | --- |
| ![Command Palette](docs/images/command-palette-dark.png) | ![Quick Capture Launcher](docs/images/quick-capture-dark.png) |

*All screenshots are rendered exclusively with `--mock` synthetic demo data.*

</details>

## Quick Start

### Option 1: Download a Prebuilt Package

Grab the latest Windows (`.exe` installer or `.zip`), macOS (`.dmg` or `.zip`), or Linux (`.deb`, `.rpm`, `.tar.gz`) package from [GitHub Releases](https://github.com/DeliciousBuding/didadesk/releases). See [Install, Verify & Signed Updates](docs/release.md) for SHA-256 checksum and SLSA attestation checks.

### Option 2: Run from Source

Requires Go 1.27+. To sync a real Dida365 / TickTick account, install and sign in with [DidaCLI](https://github.com/DeliciousBuding/dida-cli) (`dida doctor --verify --json`).

```bash
# 1. Try immediately with deterministic synthetic mock data (zero network / zero real account access)
go run ./cmd/didadesk --mock

# 2. Connect to your local DidaCLI installation
go run ./cmd/didadesk --didacli

# 3. Privacy-first in-memory session (never reads or writes local cache.json)
go run ./cmd/didadesk --didacli --no-cache
```

### Key CLI Flags

| Flag | Description |
| --- | --- |
| `--mock` | Run with built-in deterministic synthetic demo backend (no real account touched) |
| `--didacli` | Force local `dida` CLI JSON protocol backend |
| `--dida-bin <path>` | Explicit `dida` executable path (or `DIDA_BIN` env var) |
| `--dida-config-dir <dir>` | Isolated `DIDA_CONFIG_DIR` forwarded to `dida` (also partitions local cache) |
| `--data <dir>` | Isolated directory for non-secret `settings.json`, `cache.json`, and `instance.lock` |
| `--no-cache` | Strictly in-memory session (no disk cache read/write) |
| `--appearance <mode>` | Override theme on launch: `system` \| `light` \| `dark` |

## Development & Verification

```bash
# Lint, unit tests, 100-round state-machine property tests, and headless UI tests
go vet ./...
go test -race -count=1 ./...

# Public hygiene, brand SVG/PNG consistency, and version/link checks
python3 scripts/check_public.py --tracked
python3 scripts/generate_brand.py --check
python3 scripts/check_repository.py

# Render high-DPI synthetic UI previews
DIDADESK_RENDER_DIR=.local/previews go test -run TestVisualRenderHierarchyAndSnapshots ./internal/ui
```

See [FEATURE_MAP.md](FEATURE_MAP.md) for the complete interactive key map, E2E `-tags e2e` MyGo automation socket build, and platform notes.

## Documentation

- [中文说明 (`README.zh-CN.md`)](README.zh-CN.md)
- [Install, Verify & Signed Updates (`docs/release.md`)](docs/release.md)
- [Architecture (`docs/architecture.md`)](docs/architecture.md)
- [Native Interface Design (`docs/design.md`)](docs/design.md)
- [Privacy, Security & Local Isolation (`docs/privacy-security.md`)](docs/privacy-security.md)
- [Security Policy (`SECURITY.md`)](SECURITY.md)

## License

[MIT](LICENSE)
