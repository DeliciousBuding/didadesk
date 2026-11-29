"""Package built DidaDesk artifacts with CycloneDX SBOM and SHA256SUMS."""
import argparse
import hashlib
import json
from pathlib import Path
import shutil
import subprocess
import zipfile


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--platform", required=True, help="GOOS/GOARCH, e.g. windows/amd64")
    args = parser.parse_args()

    root = Path(__file__).resolve().parents[1]
    config = json.loads((root / "mygo.json").read_text(encoding="utf-8"))
    version, slug, name = config["version"], config["slug"], config["name"]
    operating_system, architecture = args.platform.split("/")
    build = root / config.get("out", "build") / f"{operating_system}-{architecture}"
    if not build.is_dir():
        raise SystemExit(f"Build directory not found: {build}")

    prefix = f"{slug}-{version}-{operating_system}-{architecture}"
    dist = root / "dist" / prefix
    if dist.exists():
        shutil.rmtree(dist)
    dist.mkdir(parents=True)

    notice_files = [p for p in ["LICENSE", "NOTICE", "docs/privacy-security.md"] if (root / p).is_file()]

    if operating_system == "windows":
        src_exe = build / f"{name}.exe"
        if not src_exe.is_file():
            raise SystemExit(f"Missing Windows executable: {src_exe}")
        portable_exe = dist / f"{prefix}.exe"
        shutil.copy2(src_exe, portable_exe)
        with zipfile.ZipFile(dist / f"{prefix}.zip", "w", zipfile.ZIP_DEFLATED) as archive:
            archive.write(portable_exe, f"{name}.exe")
            for rel in notice_files:
                archive.write(root / rel, rel)
        for installer in build.glob(f"{slug}-setup-{version}-{architecture}.exe"):
            shutil.copy2(installer, dist / installer.name)
    elif operating_system == "darwin":
        bundle = build / f"{name}.app"
        if not bundle.is_dir():
            raise SystemExit(f"Missing macOS bundle: {bundle}")
        if shutil.which("ditto"):
            staging = dist / ".bundle-stage"
            staging.mkdir()
            try:
                subprocess.run(["ditto", str(bundle), str(staging / f"{name}.app")], check=True)
                for rel in notice_files:
                    target = staging / rel
                    target.parent.mkdir(parents=True, exist_ok=True)
                    shutil.copy2(root / rel, target)
                subprocess.run(
                    ["ditto", "-c", "-k", "--sequesterRsrc", str(staging), str(dist / f"{prefix}.zip")],
                    check=True,
                )
            finally:
                shutil.rmtree(staging, ignore_errors=True)
        else:
            with zipfile.ZipFile(dist / f"{prefix}.zip", "w", zipfile.ZIP_DEFLATED) as archive:
                for path in bundle.rglob("*"):
                    if path.is_file():
                        member = zipfile.ZipInfo(path.relative_to(build).as_posix())
                        member.create_system = 3
                        member.external_attr = (0o100755 if "MacOS" in path.parts else 0o100644) << 16
                        member.compress_type = zipfile.ZIP_DEFLATED
                        archive.writestr(member, path.read_bytes())
                for rel in notice_files:
                    archive.write(root / rel, rel)
        for image in build.glob(f"{slug}-{version}-{architecture}.dmg"):
            shutil.copy2(image, dist / image.name)
    else:
        debian_version = version.replace("-", "~", 1)
        linux_packaged = 0
        for pattern in [
            f"{slug}_{debian_version}_{architecture}.deb",
            f"{slug}-{version}-linux-{architecture}.tar.gz",
            f"{slug}-{version}-*.rpm",
        ]:
            for path in build.glob(pattern):
                shutil.copy2(path, dist / path.name)
                linux_packaged += 1
        if linux_packaged == 0:
            raise SystemExit(f"No distributable Linux package or archive found in {build}")

    # Generate CycloneDX 1.5 Go module SBOM.
    modules = []
    raw = subprocess.check_output(["go", "list", "-m", "-json", "all"], cwd=root, text=True)
    decoder = json.JSONDecoder()
    while raw.strip():
        raw = raw.lstrip()
        module, index = decoder.raw_decode(raw)
        raw = raw[index:]
        comp = {"type": "library", "name": module["Path"]}
        if "Version" in module:
            comp["version"] = module["Version"]
        modules.append(comp)
    sbom = {
        "bomFormat": "CycloneDX",
        "specVersion": "1.5",
        "version": 1,
        "metadata": {"component": {"type": "application", "name": name, "version": version}},
        "components": modules,
    }
    (dist / f"{prefix}.sbom.json").write_text(json.dumps(sbom, indent=2) + "\n", encoding="utf-8")

    checksum_name = f"SHA256SUMS-{operating_system}-{architecture}.txt"
    files = sorted(p for p in dist.iterdir() if p.is_file() and p.name != checksum_name)
    (dist / checksum_name).write_text(
        "".join(f"{hashlib.sha256(p.read_bytes()).hexdigest()}  {p.name}\n" for p in files),
        encoding="utf-8",
    )
    print(f"Packaged {prefix} ({len(files)} files + {checksum_name})")


if __name__ == "__main__":
    main()
