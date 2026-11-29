"""Verify a packaged native DidaDesk binary on its matching platform using isolated mock data."""
import argparse
import json
import os
from pathlib import Path
import platform
import subprocess
import tempfile


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--platform", required=True, help="GOOS/GOARCH matching current runner")
    parser.add_argument("--directory", default="build", help="build output root directory")
    parser.add_argument("--binary", help="optional explicit executable path (skips platform build lookup)")
    parser.add_argument("--gui-smoke", action="store_true", help="also launch a real --mock window briefly")
    args = parser.parse_args()

    root = Path(__file__).resolve().parents[1]
    config = json.loads((root / "mygo.json").read_text(encoding="utf-8"))
    host_os = {"Windows": "windows", "Darwin": "darwin", "Linux": "linux"}[platform.system()]
    host_arch = {"amd64": "amd64", "x86_64": "amd64", "arm64": "arm64", "aarch64": "arm64"}[platform.machine().lower()]
    if args.platform != f"{host_os}/{host_arch}":
        raise SystemExit("native package verification must run on the matching host architecture")

    if args.binary:
        executable = Path(args.binary).resolve()
    else:
        stage = Path(args.directory).resolve() / f"{host_os}-{host_arch}"
        name = config["name"]
        if host_os == "windows":
            executable = stage / f"{name}.exe"
        elif host_os == "darwin":
            executable = stage / f"{name}.app" / "Contents" / "MacOS" / name
        else:
            executable = stage / config["slug"]

    if not executable.is_file():
        raise SystemExit(f"Packaged executable not found: {executable}")

    expected_version = f"{config['name']} {config['version']}"
    options = {"creationflags": subprocess.CREATE_NO_WINDOW} if host_os == "windows" else {}

    with tempfile.TemporaryDirectory(prefix="didadesk-pkg-check-") as temp_dir:
        out = subprocess.check_output(
            [str(executable), "--version"],
            text=True,
            encoding="utf-8",
            timeout=20,
            **options,
        ).strip()
        if out != expected_version:
            raise SystemExit(f"Version mismatch: got {out!r}, expected {expected_version!r}")

        # Verify privacy guardrail: --screenshot must fail without --mock.
        guard = subprocess.run(
            [str(executable), "--didacli", "--data", temp_dir, "--screenshot", str(Path(temp_dir) / "deny.png")],
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            text=True,
            encoding="utf-8",
            timeout=20,
            **options,
        )
        if guard.returncode == 0:
            raise SystemExit("Privacy guard failed: --screenshot was allowed outside --mock mode")

        if args.gui_smoke:
            shot = Path(temp_dir) / "smoke.png"
            subprocess.run(
                [
                    str(executable),
                    "--mock",
                    "--no-cache",
                    "--data",
                    temp_dir,
                    "--auto-close",
                    "2500ms",
                    "--screenshot",
                    str(shot),
                ],
                check=True,
                timeout=30,
            )
            if not shot.is_file() or shot.stat().st_size < 1024:
                raise SystemExit("GUI smoke screenshot missing or unexpectedly small")
            if (Path(temp_dir) / "cache.json").exists():
                raise SystemExit("--no-cache violated: cache.json was created")

    print(f"Native package verification passed ({args.platform}, {out}).")


if __name__ == "__main__":
    main()
