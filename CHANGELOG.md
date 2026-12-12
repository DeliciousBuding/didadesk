# Changelog

All notable changes to DidaDesk will be documented in this file.

## [Unreleased]

## [0.1.0-alpha.2] - 2026-12-12

- Use Go 1.27.5 and verify the executable delivered inside the Linux DEB.
- Preserve unsaved Quick Capture drafts in memory when the floating window is hidden. Its success timeout cannot close a newer draft.
- Update the native UI and build tooling to MyGo 0.11.1.
- Keep the selected command visible when navigating with the keyboard. Task jumps reveal filtered results, and the empty palette builds only five task suggestions.

## [0.1.0-alpha.1] - 2026-11-29

### Added
- Native MyGo 0.10 3-pane desktop workspace with keyed virtualized task list, quick capture, and Command Palette (`Ctrl/Cmd+K`).
- DidaCLI `--json` protocol adapter with zero HTTP protocol duplication and strict error secret redaction.
- Fail-closed recurring task single-occurrence reschedule (`--occurrence`) with Dry-Run preview across UI, Core, and Backend layers.
- Native MyGo date/time/calendar pickers (`ui.DateInput`, `ui.TimeInput`), tag chips (`ui.TokenField`), resizable split workspace (`ui.Split`), Markdown note preview (`ui/markdown`), system tray, and global hotkey quick-capture launcher panel.
- Privacy & isolation controls: allowlisted subprocess environment, `--dida-config-dir`, `--no-cache` in-memory mode, one-click cache wipe, and `--screenshot` mock-only guard.
- Build/packaging/verification scripts (`scripts/generate_brand.py`, `scripts/build.py`, `scripts/package.py`, `scripts/check_native_package.py`, `scripts/check_public.py`) and SHA-pinned GitHub Actions CI.
