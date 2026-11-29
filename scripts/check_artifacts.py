"""Verify packaged release archives, binary headers, SHA256SUMS, and optional MyGo Ed25519 update manifests."""
import argparse
import hashlib
import json
from pathlib import Path
import plistlib
import struct
import subprocess
import sys
import tarfile
from urllib.parse import urlparse
import zipfile


def check_binary(data, target):
    operating_system, architecture = target.split("/")
    if operating_system == "windows":
        if len(data) < 64 or data[:2] != b"MZ":
            raise SystemExit("Windows package is missing a PE executable")
        offset = struct.unpack_from("<I", data, 60)[0]
        if offset + 6 > len(data) or data[offset : offset + 4] != b"PE\0\0":
            raise SystemExit("invalid Windows PE header")
        machine = struct.unpack_from("<H", data, offset + 4)[0]
        expected = {"amd64": 0x8664, "arm64": 0xAA64}[architecture]
    elif operating_system == "darwin":
        if len(data) < 8 or data[:4] != b"\xcf\xfa\xed\xfe":
            raise SystemExit("macOS package is missing a 64-bit Mach-O executable")
        machine = struct.unpack_from("<I", data, 4)[0]
        expected = {"amd64": 0x01000007, "arm64": 0x0100000C}[architecture]
    else:
        if len(data) < 20 or data[:4] != b"\x7fELF" or data[4:6] != b"\x02\x01":
            raise SystemExit("Linux package is missing a little-endian 64-bit ELF executable")
        machine = struct.unpack_from("<H", data, 18)[0]
        expected = {"amd64": 62, "arm64": 183}[architecture]
    if machine != expected:
        raise SystemExit(f"executable architecture does not match {target}")


def check_member(name):
    parts = Path(name.replace("\\", "/")).parts
    if Path(name).is_absolute() or ".." in parts or set(parts) & {".local", ".git", "logs", "data"}:
        raise SystemExit(f"private or unsafe archive member: {name}")
    if Path(name).suffix.lower() in {".conf", ".db", ".log", ".key", ".env"}:
        raise SystemExit(f"runtime material in release archive: {name}")


def check_platform_packages(root, config, target, require_installer, require_updates):
    operating_system, architecture = target.split("/")
    version, slug, name = config["version"], config["slug"], config["name"]
    prefix = f"{slug}-{version}-{operating_system}-{architecture}"

    def asset(filename):
        matches = list(root.rglob(filename))
        if not matches:
            raise SystemExit(f"missing release asset: {filename}")
        return matches[0]

    if operating_system == "windows":
        exe = asset(f"{prefix}.exe")
        check_binary(exe.read_bytes()[:4096], target)
        with zipfile.ZipFile(asset(f"{prefix}.zip")) as archive:
            for member in [f"{name}.exe", "LICENSE", "NOTICE"]:
                if member not in archive.namelist() or archive.getinfo(member).file_size == 0:
                    raise SystemExit(f"Windows ZIP is missing {member}")
            with archive.open(f"{name}.exe") as stream:
                check_binary(stream.read(4096), target)
        if require_installer:
            installer = asset(f"{slug}-setup-{version}-{architecture}.exe")
            if installer.read_bytes()[:2] != b"MZ" or installer.stat().st_size < 1024:
                raise SystemExit("invalid Windows NSIS installer executable")
    elif operating_system == "darwin":
        with zipfile.ZipFile(asset(f"{prefix}.zip")) as archive:
            binary = f"{name}.app/Contents/MacOS/{name}"
            for member in [binary, f"{name}.app/Contents/Info.plist", "LICENSE", "NOTICE"]:
                if member not in archive.namelist():
                    raise SystemExit(f"macOS ZIP is missing {member}")
            if not (archive.getinfo(binary).external_attr >> 16) & 0o111:
                raise SystemExit("macOS executable lost Unix execute permissions")
            with archive.open(binary) as stream:
                check_binary(stream.read(4096), target)
            info = plistlib.loads(archive.read(f"{name}.app/Contents/Info.plist"))
            if info.get("CFBundleIdentifier") != config["identifier"] or info.get("CFBundleExecutable") != name:
                raise SystemExit("macOS bundle identity mismatch")
        dmg = asset(f"{slug}-{version}-{architecture}.dmg")
        with dmg.open("rb") as stream:
            if dmg.stat().st_size < 512:
                raise SystemExit("invalid macOS DMG size")
            stream.seek(-512, 2)
            if stream.read(4) != b"koly":
                raise SystemExit("invalid macOS DMG trailer")
    else:
        with asset(f"{prefix}.deb").open("rb") as stream:
            if stream.read(8) != b"!<arch>\n":
                raise SystemExit("invalid Debian package")
        with asset(f"{prefix}.rpm").open("rb") as stream:
            if stream.read(4) != b"\xed\xab\xee\xdb":
                raise SystemExit("invalid RPM package")
        with tarfile.open(asset(f"{slug}-{version}-linux-{architecture}.tar.gz")) as archive:
            binary = archive.getmember(slug)
            if not binary.isfile() or not (binary.mode & 0o111):
                raise SystemExit("Linux archive executable missing execute permission")
            with archive.extractfile(binary) as stream:
                check_binary(stream.read(4096), target)
    if require_updates:
        asset(f"update-{operating_system}-{architecture}.json")


def verify_manifest_dir(directory, config_path, require_signed):
    manifest = directory / "SHA256SUMS"
    listed = set()
    for line in manifest.read_text(encoding="utf-8").splitlines():
        if not line.strip():
            continue
        expected, name = line.split("  ", 1)
        if name in listed:
            raise SystemExit(f"duplicate checksum entry: {name}")
        listed.add(name)
        path = directory / name
        if not path.resolve().is_relative_to(directory.resolve()) or not path.is_file():
            raise SystemExit(f"invalid release manifest path: {name}")
        digest = hashlib.sha256(path.read_bytes()).hexdigest()
        if digest != expected:
            raise SystemExit(f"checksum mismatch: {name}")

    actual = {p.name for p in directory.iterdir() if p.is_file() and p.name != "SHA256SUMS"}
    if listed != actual:
        raise SystemExit(f"release files and SHA256SUMS differ: extra={actual-listed} missing={listed-actual}")

    for path in directory.iterdir():
        if path.suffix == ".zip":
            with zipfile.ZipFile(path) as archive:
                if archive.testzip() is not None:
                    raise SystemExit(f"corrupt ZIP: {path.name}")
                for info in archive.infolist():
                    check_member(info.filename)
        elif path.name.endswith(".tar.gz"):
            with tarfile.open(path) as archive:
                for info in archive:
                    check_member(info.name)
                    if info.issym() or info.islnk():
                        check_member(info.linkname)

    signed_manifests = list(directory.glob("update-*.json"))
    if require_signed and not signed_manifests:
        raise SystemExit("signed updates required but no update-*.json manifests found")
    if signed_manifests:
        config = json.loads(Path(config_path).read_text(encoding="utf-8"))
        for path in signed_manifests:
            target = path.stem.removeprefix("update-").replace("-", "/", 1)
            operating_system, _ = target.split("/")
            binary = f"{config['name']}.exe" if operating_system == "windows" else config["slug"]
            if operating_system == "darwin":
                binary = f"{config['name']}.app/Contents/MacOS/{config['name']}"
            update = json.loads(path.read_text(encoding="utf-8"))
            archive_path = directory / Path(urlparse(update["url"]).path).name
            with tarfile.open(archive_path) as archive:
                member = archive.getmember(binary)
                if not member.isfile() or (operating_system != "windows" and not (member.mode & 0o111)):
                    raise SystemExit(f"signed update archive missing executable: {archive_path.name}")
                with archive.extractfile(member) as stream:
                    check_binary(stream.read(4096), target)
        project = Path(__file__).resolve().parents[1]
        cmd = [
            "go", "run", "./internal/updates/cmd/verify",
            "--directory", str(directory.resolve()),
            "--config", str(Path(config_path).resolve()),
        ]
        if require_signed:
            cmd.append("--required")
        subprocess.run(cmd, cwd=project, check=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--directory", default="dist")
    parser.add_argument("--platform", help="require complete packages for GOOS/GOARCH")
    parser.add_argument("--require-installer", action="store_true")
    parser.add_argument("--require-signed-updates", action="store_true")
    parser.add_argument("--config", default=str(Path(__file__).resolve().parents[1] / "mygo.json"))
    args = parser.parse_args()

    root = Path(args.directory)
    if (root / "SHA256SUMS").is_file():
        verify_manifest_dir(root, args.config, args.require_signed_updates)
    else:
        manifests = sorted(root.rglob("SHA256SUMS"))
        if not manifests:
            raise SystemExit(f"no SHA256SUMS manifests found under {root}")
        for m in manifests:
            verify_manifest_dir(m.parent, args.config, args.require_signed_updates)

    if args.platform:
        config = json.loads(Path(args.config).read_text(encoding="utf-8"))
        check_platform_packages(root, config, args.platform, args.require_installer, args.require_signed_updates)
    print(f"Release artifact checks passed ({root}).")


if __name__ == "__main__":
    main()
