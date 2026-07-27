# Security Policy

## Supported versions

Security fixes are provided for the latest published release.

## Reporting a vulnerability

Use GitHub's private vulnerability reporting feature under **Security → Advisories → Report a vulnerability**. Do not disclose exploitable details in a public issue.

If private reporting is unavailable, open a public issue containing only a request for a private contact channel. Do not attach collection exports, cache files, credentials, private paths, or exploit details.

## Sensitive files

Never commit or attach:

- Collection CSV or JSON exports
- Runtime caches, history, logs, or settings
- Code-signing certificates or private keys
- GitHub tokens, API keys, passwords, or `.env` files

The repository `.gitignore` excludes the normal names and locations of these files, but contributors must still review every commit before pushing it.
