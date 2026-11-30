# Privacy

MTGA Collection Exporter does not include telemetry, advertising, analytics, or user accounts.

## Local data

Collection snapshots, exports, logs, settings, backups, and cached card metadata are stored locally under `%LOCALAPPDATA%\MTGA Collection Exporter` or in an output folder selected by the user.

## Network requests

The application may contact:

- GitHub to download or update `mtga-tracker-daemon` and to check application releases.
- Scryfall to retrieve metadata for card names that are missing from the local cache or were cached more than 7 days ago, so that bans, unbans and reprints are picked up. Cards Scryfall can't match by name, such as adventure, split and Room cards, are looked up by their public Arena card ID instead.

The application does not intentionally send Wizards credentials, player identifiers, complete collection files, or locally generated CSV files.

## Logs

Logs can contain local file paths, card counts, error messages, and software versions. Review logs before sharing them publicly.
