# Security Policy

## Reporting a Vulnerability

Please do **not** open a public GitHub issue with live cookies, access tokens,
personal task exports, or exploit details.

If you discover a security or privacy issue in DidaDesk:
1. Report it privately through GitHub Security Advisories (once the public repository is enabled) or directly to the maintainers.
2. Include reproduction steps using `--mock` synthetic fixtures whenever possible.

## Security Guarantees

- DidaDesk does **not** read, copy, or persist raw credentials from `~/.dida-cli/`.
- DidaDesk spawns `dida` with a minimal environment allowlist to avoid leaking unrelated host secrets.
- Error messages displayed in the UI or returned by internal services are redacted against credential patterns (`Bearer`, `dp_`, `t=`, JWT).
- Local disk cache (`cache.json`) can be disabled at runtime (`--no-cache`) or cleared in Settings.
- `--screenshot` is strictly blocked outside `--mock` mode to prevent accidental capture of personal tasks.
