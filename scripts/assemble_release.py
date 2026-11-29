"""Assemble verified per-platform artifacts into one unified release directory with a merged SHA256SUMS."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys

DEFAULT_TARGETS = [
    "windows/amd64",
    "windows/arm64",
    "darwin/arm64",
    "darwin/amd64",
    "linux/amd64",
]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("source", type=Path)
    parser.add_argument("destination", type=Path)
    parser.add_argument("--targets", default=",".join(DEFAULT_TARGETS))
    parser.add_argument("--require-signed-updates", action="store_true")
    parser.add_argument("--require-windows-installer", action="store_true")
    args = parser.parse_args()

    root = Path(__file__).resolve().parents[1]
    config = json.loads((root / "mygo.json").read_text(encoding="utf-8"))
    version, slug = config["version"], config["slug"]
    required_targets = [t.strip() for t in args.targets.split(",") if t.strip()]

    source, destination = args.source.resolve(), args.destination.resolve()
    if not source.is_dir():
        raise SystemExit(f"Source directory does not exist: {source}")
    if destination == source or destination in source.parents or source in destination.parents:
        raise SystemExit("Source and destination must not overlap.")

    manifests = sorted(source.rglob("SHA256SUMS"))
    if not manifests:
        raise SystemExit("No per-platform SHA256SUMS manifests found.")

    staging = destination.parent / f".assemble-{destination.name}-{os.getpid()}"
    if staging.exists():
        shutil.rmtree(staging)
    staging.mkdir(parents=True)

    try:
        seen = {}
        for manifest in manifests:
            platform_dir = manifest.parent
            subprocess.run(
                [sys.executable, str(root / "scripts/check_artifacts.py"), "--directory", str(platform_dir)],
                check=True,
            )
            for line in manifest.read_text(encoding="utf-8").splitlines():
                if not line.strip():
                    continue
                expected, name = line.split("  ", 1)
                if name in seen:
                    if seen[name] != expected:
                        raise SystemExit(f"conflicting release asset: {name}")
                    continue
                seen[name] = expected
                shutil.copy2(platform_dir / name, staging / name)

        missing = []
        for target in required_targets:
            os_name, arch = target.split("/", 1)
            prefix = f"{slug}-{version}-{os_name}-{arch}"
            expected_files = [f"{prefix}.sbom.json"]
            if args.require_signed_updates:
                expected_files.append(f"update-{os_name}-{arch}.json")
            if os_name == "windows":
                expected_files += [f"{prefix}.exe", f"{prefix}.zip"]
                if args.require_windows_installer:
                    expected_files.append(f"{slug}-setup-{version}-{arch}.exe")
            elif os_name == "darwin":
                expected_files += [f"{prefix}.zip", f"{slug}-{version}-{arch}.dmg"]
            else:
                expected_files += [f"{prefix}.deb", f"{prefix}.rpm", f"{slug}-{version}-linux-{arch}.tar.gz"]
            for fname in expected_files:
                if fname not in seen:
                    missing.append(f"{target}:{fname}")
        if missing:
            raise SystemExit("Missing required release assets: " + ", ".join(missing))

        checksums = []
        for name in sorted(seen):
            digest = hashlib.sha256((staging / name).read_bytes()).hexdigest()
            checksums.append(f"{digest}  {name}\n")
        (staging / "SHA256SUMS").write_text("".join(checksums), encoding="utf-8")

        check_cmd = [sys.executable, str(root / "scripts/check_artifacts.py"), "--directory", str(staging)]
        if args.require_signed_updates:
            check_cmd.append("--require-signed-updates")
        subprocess.run(check_cmd, check=True)

        if destination.exists():
            shutil.rmtree(destination)
        staging.replace(destination)
        print(f"Assembled {len(checksums)} verified release assets into {destination}.")
    except BaseException:
        shutil.rmtree(staging, ignore_errors=True)
        raise


if __name__ == "__main__":
    main()
