# MTGA Collection Exporter

A Windows desktop application that reads a live Magic: The Gathering Arena collection through `mtga-tracker-daemon` and exports it to CSV.

## Downloads

Use the assets attached to the latest GitHub release:

- **Online Setup** — small bootstrap installer that downloads the current offline installer from this repository and verifies its SHA-256 checksum.
- **Offline Setup** — self-contained application installer with its uninstaller bundled. It does not include the third-party tracker daemon; the application downloads that component on first use.
- **Portable ZIP** — run the application without installing it. Remove a portable copy by deleting its extracted folder.

## Features

- Basic and Scryfall-enriched exports
- Persistent incremental Scryfall cache
- Printing-level and aggregated deckbuilding exports
- Format filtering for Standard, Alchemy, Explorer, Historic, Timeless, and Brawl
- Built-in and custom export profiles in a dedicated profile editor
- Collection history, backups, statistics, and sanity checks
- Background exports with progress and cancellation
- Compact export workflow with collapsible diagnostic details
- Follows the Windows light or dark mode setting and accent colour
- Automatic tracker-daemon update checks
- Automatic application update checks and SHA-256-verified downloads
- No telemetry or account credentials

## Requirements

- Windows 10 or later, 64-bit
- MTG Arena open and logged in
- Internet access for the initial tracker-daemon download and card details from Scryfall

## Basic use

1. Open MTG Arena and log in.
2. Open **Decks** or **Collection**.
3. Start MTGA Collection Exporter.
4. Choose a profile and where to save the file.
5. Select **Export collection**.

Application data is stored under:

```text
%LOCALAPPDATA%\MTGA Collection Exporter
```

## Privacy

The application does not transmit collection files, credentials, player identifiers, or telemetry. Rich exports send card names to Scryfall when they are missing from the local cache or their cached data is more than 7 days old. Cards Scryfall can't match by name are looked up by their public Arena card ID instead. GitHub is contacted for application and tracker-daemon downloads. See [PRIVACY.md](PRIVACY.md).

## Building

Install Go and run from PowerShell:

```powershell
.\TEST-APP.cmd -BuildOnly
```

This invokes the release script with a one-process execution-policy bypass, installs the pinned `go-winres` build tool, runs tests, builds the Windows executables, bundles the uninstaller into Offline Setup, creates both installers and the portable archive, and writes only the five publishable release assets to `dist`.

To build, verify, and launch the exact portable release with isolated test data:

```powershell
.\TEST-APP.cmd -Fresh
```

See [docs/TESTING.md](docs/TESTING.md) for the complete pre-release checklist.

## Security

Do not open public issues containing collection data, logs with personal paths, or suspected vulnerabilities. Follow [SECURITY.md](SECURITY.md).

## Licence

Authored by **CowOnClorox**.

This project is free software licensed under **GNU GPL v3.0 or later**. It is distributed without warranty. See [LICENSE](LICENSE).

## Unofficial fan-content notice

MTGA Collection Exporter is unofficial Fan Content permitted under the Wizards of the Coast Fan Content Policy. It is not approved or endorsed by Wizards. Portions of the materials used are property of Wizards of the Coast.
