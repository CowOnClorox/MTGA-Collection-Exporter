# MTGA Collection Exporter v1.1.0

This release redesigns the app's windows. Exports work the same way and write the same files.

## A cleaner window

- The main window shows the profile, a sentence describing what it exports, where it saves, and one Export collection button.
- Progress, results and update notices appear in a status line instead of pop-ups. After an export you can open the file or its folder from there.
- Exports with card details also show how the exported copies split across the five colours, multicolour and colourless.
- The File, Tools and Help menus are now one More options menu (the ⋯ button).
- The profile editor is grouped into Contents and Files, previews the file name it will save as, and switches off options that don't apply.

## Light and dark mode

The app follows your Windows light or dark mode setting and accent colour, including the title bar and menus, and switches as soon as you change them. High contrast themes use your system colours.

## Sharper on high-DPI screens

The interface now scales with your display settings and adjusts when you move it to another monitor.

## Profile names

The built-in profiles have plainer names:

| Before | Now |
| --- | --- |
| Basic — all printings | All printings |
| Rich — all printings | All printings with card details |
| Deckbuilding — aggregate by name | Deckbuilding |
| Standard deckbuilding | Standard deckbuilding |
| Changes since previous export | Changes since last export |

Your selected profile, custom profiles and settings carry over.

## Downloads

- **Online Setup** downloads and verifies the current offline installer.
- **Offline Setup** contains the application and its uninstaller.
- **Portable ZIP** runs without installation and is removed by deleting its extracted folder.

The tracker daemon is downloaded on first use and is not included in the release packages.
