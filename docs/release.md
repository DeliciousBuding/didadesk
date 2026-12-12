# Installation, Verification & Signed Updates

DidaDesk is distributed as native GPU-rendered desktop binaries (no Electron, no bundled browser) built from GitHub Actions on each target OS.

## 1. Platform Packages

Every GitHub Release includes:

| Platform | Artifacts | Signed In-App Updates |
| --- | --- | --- |
| **Windows (`amd64`, `arm64`)** | `didadesk-setup-<ver>-<arch>.exe` (NSIS installer), `didadesk-<ver>-windows-<arch>.zip` (portable `DidaDesk.exe`), `didadesk-<ver>-windows-<arch>.exe` (standalone), `update-windows-<arch>.json` + `.tar.gz` | Supported for installer & ZIP (`DidaDesk.exe`); version-named standalone `.exe` uses manual Releases updates |
| **macOS (`arm64`, `amd64`)** | `didadesk-<ver>-<arch>.dmg`, `didadesk-<ver>-darwin-<arch>.zip` (`DidaDesk.app`), `update-darwin-<arch>.json` + `.tar.gz` | Supported |
| **Linux (`amd64`)** | `didadesk-<ver>-linux-amd64.deb`, `.rpm`, `.tar.gz` (with `install.sh`), `update-linux-amd64.json` | Supported for user-writable `~/.local` installs |

Every release also ships a unified `SHA256SUMS`, per-platform CycloneDX 1.5 SBOMs (`*.sbom.json`), and GitHub SLSA Build Provenance Attestations.

Release builds pin `CGO_ENABLED=0` so a local C compiler does not change the app's system library requirements. On the Linux runner, the native check uses the executable from the extracted `.deb`, not the loose build output. This checks the delivered launcher and CLI, not an OS installation or a signed update.

## 2. Verifying Downloads (SHA-256 & Attestation)

Verify checksums before running an artifact:

```bash
# macOS / Linux
sha256sum -c SHA256SUMS --ignore-missing
```

```powershell
# Windows (PowerShell)
Get-FileHash .\didadesk-<ver>-windows-amd64.zip -Algorithm SHA256
# Compare with SHA256SUMS
```

Verify GitHub Artifact Attestation (requires [GitHub CLI](https://cli.github.com/)):

```bash
gh attestation verify didadesk-<ver>-windows-amd64.zip --repo DeliciousBuding/didadesk
```

## 3. Signed In-App Updates (Fail-Closed)

DidaDesk integrates MyGo's native updater backed by an embedded Ed25519 public key (`mygo.json` → `updates.publicKey`):

- **Zero background network traffic by default**: automatic update checks are **disabled by default**. You can check manually via **Settings → 版本与签名更新 → 检查更新…** or the system tray menu, or opt in to automatic checks.
- **Ed25519 archive verification**: MyGo's updater verifies the SHA-256 digest of each downloaded update archive against the embedded Ed25519 public key before staging or installing it; tampered archive bytes fail closed. In CI, `internal/updates` also verifies each `update-*.json` manifest's release version, HTTPS repository download URL, file size, and archive signature prior to publication.
- **Channel choice**: pre-release builds default to the `preview` channel; stable builds default to `stable`. Switching back to `stable` never downgrades an installed version.
- **Manual fallback**: development builds or renamed standalone Windows `.exe` downloads refuse silent self-update and direct you to GitHub Releases.

## 4. OS SmartScreen / Gatekeeper Notices (Unsigned Alpha Releases)

Early alpha releases are signed with DidaDesk's Ed25519 updater key and carry GitHub SLSA attestations, but may not yet have paid Authenticode (Windows) or Apple Developer ID notarization (macOS) certificates:

- **Windows SmartScreen**: if Windows displays *"Windows protected your PC"*, verify the SHA-256 checksum / `gh attestation verify` first, then select **More info → Run anyway**.
- **macOS Gatekeeper**: after verifying the checksum / attestation, right-click `DidaDesk.app` → **Open**, or run `xattr -dr com.apple.quarantine /Applications/DidaDesk.app`.

## 5. Uninstalling & Cleaning Local Data

- **Application binary**:
  - Windows installer: use Windows **Settings → Apps → DidaDesk → Uninstall**.
  - Portable ZIP / macOS `.app`: delete the extracted folder or drag `DidaDesk.app` to Trash.
  - Linux `.deb` / `.rpm`: `sudo apt remove didadesk` or `sudo rpm -e didadesk`.
- **Local non-secret desktop state** (`settings.json`, `cache.json`, `update-channel.json`):
  - Windows: `%LOCALAPPDATA%\DidaDesk`
  - macOS: `~/Library/Application Support/DidaDesk`
  - Linux: `${XDG_CONFIG_HOME:-~/.config}/DidaDesk`
- Uninstalling DidaDesk never removes or modifies your `dida` CLI installation or `~/.dida-cli/` credentials.
