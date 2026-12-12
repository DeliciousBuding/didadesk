"""Build DidaDesk native packages via pinned MyGo tooling using a clean source snapshot."""
import argparse
import json
import os
from pathlib import Path
import platform
import shutil
import subprocess
import tempfile


def signing_configuration(config, environment):
    """Apply optional OS signing inputs only to the disposable build snapshot."""
    result = json.loads(json.dumps(config))
    windows = result.get("windows", {})
    certificate = environment.get("DIDADESK_WINDOWS_CERTIFICATE")
    sign_command = environment.get("DIDADESK_WINDOWS_SIGN_COMMAND")
    if certificate and sign_command:
        raise SystemExit("Choose a Windows certificate or a signing command, not both.")
    if certificate:
        cert_path = Path(certificate).expanduser().resolve()
        if not cert_path.is_file():
            raise SystemExit("DIDADESK_WINDOWS_CERTIFICATE is not a file.")
        windows.pop("signCommand", None)
        windows["certificate"] = str(cert_path)
    elif sign_command:
        windows.pop("certificate", None)
        windows["signCommand"] = sign_command
    if windows:
        result["windows"] = windows

    macos = result.get("macos", {})
    if identity := environment.get("DIDADESK_MACOS_SIGNING_IDENTITY"):
        macos["signingIdentity"] = identity
    if profile := environment.get("DIDADESK_MACOS_NOTARY_PROFILE"):
        macos["notarize"] = {"keychainProfile": profile}
        if keychain := environment.get("DIDADESK_MACOS_NOTARY_KEYCHAIN"):
            macos["notarize"]["keychain"] = str(Path(keychain).expanduser().resolve())
    if macos:
        result["macos"] = macos
    return result


def copy_clean_source(root, destination):
    """Copy tracked + non-ignored source files only (never .local, secrets, or build outputs)."""
    tracked = subprocess.check_output(
        ["git", "ls-files", "-z", "--cached", "--others", "--exclude-standard"],
        cwd=root,
    ).decode("utf-8").split("\0")
    for name in tracked:
        if not name:
            continue
        source = root / name
        if not source.is_file() or source.is_symlink():
            continue
        target = destination / name
        target.parent.mkdir(parents=True, exist_ok=True)
        shutil.copy2(source, target)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--platform", help="target GOOS/GOARCH list, e.g. windows/amd64,darwin/arm64")
    parser.add_argument("--skip-installer", action="store_true", help="skip NSIS Windows installer generation")
    parser.add_argument("--skip-dmg", action="store_true", help="skip macOS DMG packaging")
    parser.add_argument("--require-signed-updates", action="store_true",
                        help="fail unless MYGO_UPDATER_PRIVATE_KEY and updates.publicKey are configured")
    args = parser.parse_args()

    root = Path(__file__).resolve().parents[1]
    env = os.environ.copy()
    # Follow MyGo's pure-Go release path even when the caller enables cgo.
    env["CGO_ENABLED"] = "0"
    config = json.loads((root / "mygo.json").read_text(encoding="utf-8"))
    updates_cfg = config.get("updates")
    if args.require_signed_updates:
        if not updates_cfg or not updates_cfg.get("publicKey") or not (updates_cfg.get("github") or updates_cfg.get("url")):
            raise SystemExit("Signed updates require updates.publicKey and updates.github/url in mygo.json.")
        if not env.get("MYGO_UPDATER_PRIVATE_KEY"):
            raise SystemExit("Signed updates require MYGO_UPDATER_PRIVATE_KEY in environment.")

    build_config = signing_configuration(config, env)
    host_os = {"Windows": "windows", "Darwin": "darwin", "Linux": "linux"}[platform.system()]
    host_arch = {"amd64": "amd64", "x86_64": "amd64", "arm64": "arm64", "aarch64": "arm64"}[platform.machine().lower()]
    platforms = args.platform or f"{host_os}/{host_arch}"

    out_dir = root / config.get("out", "build")
    out_dir.mkdir(parents=True, exist_ok=True)

    with tempfile.TemporaryDirectory(prefix="didadesk-build-") as stage_raw:
        stage = Path(stage_raw)
        copy_clean_source(root, stage)
        (stage / "mygo.json").write_text(json.dumps(build_config, indent=2) + "\n", encoding="utf-8")

        cmd = ["go", "tool", "mygo", "build", "-platform", platforms, "-o", str(out_dir)]
        if args.skip_installer:
            cmd.append("-skip-installer")
        if args.skip_dmg:
            cmd.append("-skip-dmg")

        subprocess.run(cmd, cwd=stage, env=env, check=True)
    print(f"Built DidaDesk ({platforms}) into {out_dir}")


if __name__ == "__main__":
    main()
