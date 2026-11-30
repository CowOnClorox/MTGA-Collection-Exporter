# MTGA Collection Exporter v1.0.5

This patch fills in metadata for cards that Scryfall could not match by name.

## Fixes

- Look up cards by their Arena ID when Scryfall's name lookup misses them. This affects cards with two parts or names: adventures such as Brazen Borrower, Duskmourn Rooms, split cards, transforming cards and Alchemy rebalanced ("A-") cards. Previously they exported with blank set names, rarity and legalities.
- Format-filtered exports (for example Standard only) no longer fail with "legality is unavailable" because of those cards. A card can still block a filtered export if Scryfall does not recognise its Arena ID either.

## Privacy

Rich exports now also send the public Arena card ID of each card that cannot be matched by name. No other data is sent.

## After updating

Your next Rich export looks these cards up one at a time, which adds a few seconds. They are cached afterwards like other cards.

## Downloads

- **Online Setup** downloads and verifies the current offline installer.
- **Offline Setup** contains the application and its uninstaller.
- **Portable ZIP** runs without installation and is removed by deleting its extracted folder.

The tracker daemon is downloaded on first use and is not included in the release packages.
