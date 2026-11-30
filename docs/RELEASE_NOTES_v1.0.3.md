# MTGA Collection Exporter v1.0.3

This patch fixes stale format legalities in Rich exports.

## Fixes

- Re-fetch cached Scryfall metadata once it is more than 7 days old. Previously a card's legalities were cached permanently, so bans, unbans, reprints and rotation never reached exports unless the cache was cleared.
- Apply refreshed legalities to every cached printing of a card. Previously a full metadata refresh could still leave an older owned printing with its old legality.

## Security

- Build with Go 1.26.11. The previous toolchain, Go 1.26.5, has 18 known standard-library vulnerabilities, mostly in `net/http`, which the app uses for downloads and Scryfall requests.

## After updating

Your next Rich export re-checks every card cached more than 7 days ago, so it takes longer than usual. Later exports return to normal speed.

## Downloads

- **Online Setup** downloads and verifies the current offline installer.
- **Offline Setup** contains the application and its uninstaller.
- **Portable ZIP** runs without installation and is removed by deleting its extracted folder.

The tracker daemon is downloaded on first use and is not included in the release packages.
