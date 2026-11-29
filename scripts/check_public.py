"""Check tracked or source files for private runtime material, local paths, or secrets."""
import argparse
import os
from pathlib import Path
import re
import subprocess

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("--tracked", action="store_true")
parser.add_argument("--history", action="store_true", help="also scan published branch/tag commit history and author metadata")
parser.add_argument("--extra-terms-file", default=os.environ.get("DIDADESK_PRIVATE_TERMS_FILE", ""),
                    help="optional local out-of-repo file with one extra forbidden literal/regex per line")
args = parser.parse_args()

root = Path(__file__).resolve().parents[1]
if args.tracked:
    raw = subprocess.check_output(["git", "ls-files", "-z"], cwd=root)
    files = [root / name.decode("utf-8") for name in raw.split(b"\0") if name]
else:
    ignored = {".git", ".local", ".worktrees", "build", "bin", "dist", "artifacts", "data", "__pycache__"}
    files = [
        p for p in root.rglob("*")
        if p.is_file() and not set(p.relative_to(root).parts).intersection(ignored)
    ]

patterns = [
    ("windows-abs-path", re.compile(r"(?i)[A-Z]:[\\/](?:Users|Code)[\\/]")),
    ("unix-home-path", re.compile(r"(?<![:/\w])/(?:home|Users)/[A-Za-z0-9_.-]+/")),
    ("private-key", re.compile(r"-----BEGIN (?:RSA |EC |OPENSSH |ED25519 )?PRIVATE KEY-----")),  # leak-guard-allow:LG-CCF1466D
    ("github-token", re.compile(r"\b(?:gh[pousr]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{30,})\b")),
    ("dida-mcp-token", re.compile(r"\bdp_[A-Za-z0-9_-]{12,}\b")),
    ("jwt", re.compile(r"\beyJ[A-Za-z0-9_-]{16,}\.[A-Za-z0-9_-]{16,}\.[A-Za-z0-9_-]{16,}\b")),
    ("tailscale-host", re.compile(r"(?i)\b[a-z0-9-]+\.ts\.net\b")),
    ("aws-key", re.compile(r"\bAKIA[0-9A-Z]{16}\b")),
    ("api-key-literal", re.compile(r"\bsk-(?:ant-|proj-)?[A-Za-z0-9_-]{24,}\b")),
    ("cookie-t-literal", re.compile(r"(?i)\bt=[A-Za-z0-9._~+/=%-]{20,}")),
    ("bearer-literal", re.compile(r"(?i)\bBearer\s+[A-Za-z0-9._~+/=-]{20,}")),
    ("cn-mobile", re.compile(r"(?<!\d)1[3-9]\d{9}(?!\d)")),
]

if args.extra_terms_file:
    terms_path = Path(args.extra_terms_file).expanduser()
    if not terms_path.is_file():
        raise SystemExit(f"extra terms file not found: {terms_path}")
    for line_no, line in enumerate(terms_path.read_text(encoding="utf-8").splitlines(), 1):
        term = line.strip()
        if not term or term.startswith("#"):
            continue
        patterns.append((f"extra-term:{line_no}", re.compile(r"(?i)\b" + re.escape(term) + r"\b")))

private_directories = {".local", ".worktrees", "data", "build", "dist", "artifacts", "bin"}
private_suffixes = {".db", ".db-wal", ".db-shm", ".log", ".key", ".pem", ".p12", ".pfx", ".exe", ".dmg", ".deb", ".rpm"}
private_names = {
    "cookie.json",
    "official-mcp-token.json",
    "openapi-oauth.json",
    "openapi-client.json",
    "cache.json",
    "settings.json",
    "state.json",
    "instance.json",
    "update-channel.json",
    "mygo-update.key",
}

failures = []
raster_assets = []
for path in files:
    if not path.exists():
        continue
    relative = path.relative_to(root).as_posix()
    env_file = path.name == ".env" or (
        path.name.startswith(".env.") and path.name not in {".env.example", ".env.sample"}
    )
    if (
        path.suffix.lower() in private_suffixes
        or path.name in private_names
        or env_file
        or (set(Path(relative).parts) & private_directories)
    ):
        failures.append(f"{relative}: private or generated file")
        continue
    if path.suffix.lower() in {".png", ".jpg", ".jpeg", ".webp", ".gif", ".ico"}:
        raster_assets.append(relative)
        blob = path.read_bytes()
        for label, rx in patterns:
            if label == "cn-mobile":
                continue
            if rx.search(blob.decode("latin1")):
                failures.append(f"{relative}: binary metadata matched {label}")
        continue
    text = path.read_text(encoding="utf-8", errors="replace")
    for label, pattern in patterns:
        if relative == "scripts/check_public.py" and label == "private-key":
            continue
        if pattern.search(text):
            failures.append(f"{relative}: matched {label}")

if args.history:
    revs = subprocess.check_output(["git", "rev-list", "--branches", "--tags"], cwd=root, text=True).splitlines()
    for rev in revs:
        meta = subprocess.check_output(
            ["git", "show", "-s", "--format=%an <%ae> %cn <%ce> %s", rev],
            cwd=root,
            text=True,
            encoding="utf-8",
            errors="replace",
        )
        for label, pattern in patterns:
            if pattern.search(meta):
                failures.append(f"commit {rev[:8]} metadata: matched {label}")
        diff = subprocess.check_output(
            ["git", "show", "--format=", rev],
            cwd=root,
            text=True,
            encoding="utf-8",
            errors="replace",
        )
        for label, pattern in patterns:
            if label in {"cn-mobile", "private-key"}:
                continue
            if pattern.search(diff):
                failures.append(f"commit {rev[:8]} diff: matched {label}")

if failures:
    raise SystemExit("\n".join(failures))

print(f"Public source hygiene checks passed ({len(files)} files, {len(raster_assets)} raster assets checked).")
