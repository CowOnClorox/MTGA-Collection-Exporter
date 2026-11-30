# Changelog

## 1.1.0

- Redesigned the main window and profile editor with a simpler layout in the Windows 11 style.
- Followed the Windows light or dark mode setting and accent colour, including the title bar and menus, and switched live when either changes. High contrast themes use the system colours.
- Scaled the interface correctly on high-DPI displays and when moving between monitors.
- Replaced the menu bar with a More options menu, and the export and update pop-ups with a status line that links to the exported file and folder.
- Showed a colour breakdown of the exported copies after exports with card details.
- Renamed the built-in profiles in plain language and described each one in a sentence.
- Made the profile editor preview the file name, switch off options that don't apply, and reject duplicate profile names.
- Added keyboard navigation with Tab, Enter and Esc.

## 1.0.5

- Looked up cards by Arena ID when Scryfall cannot match them by name, so adventure, split, Room, transforming and Alchemy rebalanced cards get metadata and legalities instead of blank values.
- Format-filtered exports no longer fail with "legality is unavailable" because of those cards, unless Scryfall does not recognise a card's Arena ID either.

## 1.0.4

- Setup retries replacing an existing installation for up to 10 seconds while Windows or antivirus still holds the old files, and restores the previous version if it cannot.

## 1.0.3

- Re-fetched cached Scryfall metadata after 7 days so format legalities pick up bans, unbans, reprints and rotation.
- Applied refreshed legalities to every cached printing of a card, not only the printing Scryfall returns.
- Built with Go 1.26.11, which fixes 18 standard-library vulnerabilities reported by govulncheck in Go 1.26.5.

## 1.0.2

- Hardened archive extraction against ZIP path-traversal entries.

## 1.0.1

- Retried Arena collection reads while the local tracker is still initializing.
- Replaced internal tracker stack traces with clear recovery instructions.
- Included tracker compatibility warnings when Arena's current Unity version may not be supported.

## 1.0.0

- Initial public release.
- Added Basic and Scryfall-enriched collection exports.
- Added printing-level, aggregated, format-filtered, and change-only profiles.
- Added collection history, statistics, retained backups, and suspicious-export protection.
- Added background exports, progress reporting, cancellation, and update checks.
- Added online, offline, and portable Windows packages.
- Bundled the uninstaller with the offline installer.
- Added release verification, automated tests, static analysis, vulnerability scanning, and race detection.
