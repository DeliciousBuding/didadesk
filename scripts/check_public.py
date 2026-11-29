"""Check tracked or source files for private runtime material, local paths, or secrets."""
import argparse
from pathlib import Path
import re
import subprocess

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("--tracked", action="store_true")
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
    re.compile(r"(?i)[A-Z]:[\\/](?:Users|Code)[\\/]"),
    re.compile(r"(?<![:/\w])/(?:home|Users)/[A-Za-z0-9_.-]+/"),
    re.compile(r"-----BEGIN (?:RSA |EC |OPENSSH )?PRIVATE KEY-----"),
    re.compile(r"\b(?:gh[pousr]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{30,})\b"),
    re.compile(r"\bdp_[A-Za-z0-9_-]{12,}\b"),
    re.compile(r"\beyJ[A-Za-z0-9_-]{16,}\.[A-Za-z0-9_-]{16,}\.[A-Za-z0-9_-]{16,}\b"),
]

private_directories = {".local", ".worktrees", "data", "build", "dist", "artifacts", "bin"}
private_suffixes = {".db", ".db-wal", ".db-shm", ".log", ".key", ".pem", ".p12", ".pfx", ".exe"}
private_names = {
    "cookie.json",
    "official-mcp-token.json",
    "openapi-oauth.json",
    "openapi-client.json",
    "cache.json",
    "settings.json",
    "state.json",
    "instance.json",
}

failures = []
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
    if path.suffix.lower() in {".png", ".gif", ".ico"}:
        continue
    text = path.read_text(encoding="utf-8", errors="replace")
    if any(pattern.search(text) for pattern in patterns):
        failures.append(f"{relative}: private path or credential pattern")

if failures:
    raise SystemExit("\n".join(failures))

print(f"Public source hygiene checks passed ({len(files)} files).")
