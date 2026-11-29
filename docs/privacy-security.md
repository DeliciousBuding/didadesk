# Privacy, Security & Local Isolation

DidaDesk is designed as a minimal native companion to DidaCLI with strict local privacy boundaries.

## 1. Credential Boundary (Zero Direct Access)

- DidaDesk **never** reads, parses, copies, or stores raw credential files from `~/.dida-cli/` (`cookie.json`, `official-mcp-token.json`, `openapi-oauth.json`, `openapi-client.json`).
- Health checks invoke `dida doctor --json` and inspect boolean readiness flags, CLI version, and multi-channel `identity_match` status only.
- All error strings surfaced to the UI pass through `domain.RedactSecrets` and `didacli` credential-keyword filtering before rendering.

## 2. Subprocess Environment Allowlist

When invoking `dida`, DidaDesk does **not** inherit the full parent process environment. It builds a minimal OS allowlist (`PATH`, user config/temp roots, locale/timezone, proxy/TLS variables, and optional `DIDA_CONFIG_DIR`), preventing unrelated host secrets (cloud keys, AI API tokens, etc.) from leaking into child processes.

## 3. Multi-Account & Local Data Isolation

- `--data <dir>` isolates DidaDesk's non-secret `settings.json`, `cache.json`, and OS-level `instance.lock`. Multiple independent profiles can run side by side without interfering with one another.
- `--dida-config-dir <dir>` forwards an isolated `DIDA_CONFIG_DIR` exclusively to DidaDesk's `dida` subprocesses.

## 4. Offline Cache & In-Memory (No-Cache) Mode

- By default, DidaDesk stores normalized non-secret task snapshots in `<dataDir>/cache.json` (atomic temp-file + `0600` rename) so offline views stay readable.
- Users who prefer zero plaintext task persistence on disk can:
  - Launch with `--no-cache` (strictly in-memory for the session; never reads or writes `cache.json`), or
  - Toggle off **本地离线缓存** in Settings (automatically deletes existing `cache.json`), or
  - Click **立即清除本地缓存** at any time.

## 5. Screenshot & Telemetry Guardrails

- **Zero telemetry**: DidaDesk makes no background analytics or third-party network calls. All Dida365 traffic is owned exclusively by `dida`.
- **Mock-only screenshot guard**: `--screenshot` is rejected unless `--mock` is explicitly enabled, preventing accidental capture of real personal tasks during testing or documentation updates.
- **Public hygiene gate**: `python scripts/check_public.py --tracked` blocks private directories, runtime databases/logs/caches, credential patterns, and local machine paths from entering Git.
