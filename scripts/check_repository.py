"""Check version alignment across mygo.json, internal/version, CHANGELOG.md, and local markdown links."""
import argparse
import json
from pathlib import Path
import re

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("--tag", default="", help="optional release tag vX.Y.Z to verify against mygo.json")
args = parser.parse_args()

root = Path(__file__).resolve().parents[1]
cfg = json.loads((root / "mygo.json").read_text(encoding="utf-8"))
version = cfg["version"]

go_ver_match = re.search(
    r'Version\s*=\s*"([^"]+)"',
    (root / "internal/version/version.go").read_text(encoding="utf-8"),
)
if not go_ver_match or go_ver_match.group(1) != version:
    raise SystemExit("mygo.json version and internal/version/version.go differ")

if args.tag and args.tag != f"v{version}":
    raise SystemExit(f"release tag {args.tag} does not match mygo.json version v{version}")

changelog = (root / "CHANGELOG.md").read_text(encoding="utf-8")
if f"## [{version}]" not in changelog and f"## {version}" not in changelog:
    raise SystemExit(f"CHANGELOG.md is missing a section for {version}")

for doc in [*root.glob("*.md"), *root.glob("docs/*.md")]:
    text = doc.read_text(encoding="utf-8")
    targets = re.findall(r"!?\[[^\]]*\]\(([^ )\n]+)(?:[^)\n]*)\)", text)
    targets += re.findall(r'(?:src|href)="([^"]+)"', text)
    for target in targets:
        if target.startswith(("#", "http:", "https:", "mailto:")):
            continue
        resolved = (doc.parent / target.split("#")[0]).resolve()
        if not resolved.is_relative_to(root) or not resolved.exists():
            raise SystemExit(f"{doc.relative_to(root)}: broken local link {target}")

print(f"Repository version, changelog, and local links passed ({version}).")
