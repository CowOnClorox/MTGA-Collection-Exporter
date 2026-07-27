# Privacy

MTGA Collection Exporter does not include telemetry, advertising, analytics, or user accounts.

## Local data

Collection snapshots, exports, logs, settings, backups, and cached card metadata are stored locally under `%LOCALAPPDATA%\MTGA Collection Exporter` or in an output folder selected by the user.

## Network requests

The application may contact:

- GitHub to download or update `mtga-tracker-daemon` and to check application releases.
- Scryfall to retrieve metadata for card names missing from the local cache.

The application does not intentionally send Wizards credentials, player identifiers, complete collection files, or locally generated CSV files.

## Logs

Logs can contain local file paths, card counts, error messages, and software versions. Review logs before sharing them publicly.
