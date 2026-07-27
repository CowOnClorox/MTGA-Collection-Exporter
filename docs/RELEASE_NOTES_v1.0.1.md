# MTGA Collection Exporter v1.0.1

This patch improves collection reads when MTG Arena or the local tracker is still initializing.

## Fixes

- Retry temporary inventory read failures before stopping an export.
- Apply the same readiness handling to every export profile.
- Replace internal tracker stack traces with instructions to open Arena's Decks or Collection screen and retry.
- Show the tracker's compatibility warning when the current Arena build may not yet be supported.

## Downloads

- **Online Setup** downloads and verifies the current offline installer.
- **Offline Setup** contains the application and its uninstaller.
- **Portable ZIP** runs without installation and is removed by deleting its extracted folder.

The tracker daemon is downloaded on first use and is not included in the release packages.
