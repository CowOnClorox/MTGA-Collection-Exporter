# Testing a release locally

The local test workflow builds the same portable application and installers that the GitHub Release workflow publishes. It also verifies checksums, the update manifest, required assets, and Windows file versions before launching the app.

Before manual testing, run the automated suite:

```powershell
go test -shuffle=on -count=10 ./...
go vet ./...
go run honnef.co/go/tools/cmd/staticcheck@v0.7.0 ./...
go run golang.org/x/vuln/cmd/govulncheck@v1.6.0 ./...
```

The race detector runs against the core package on Linux in GitHub Actions.

## Quick test

Close any installed copy of MTGA Collection Exporter, then run from PowerShell in the repository:

```powershell
.\TEST-APP.cmd -Fresh
```

The app starts with isolated settings under `build\local-test-data`, so test profiles and history do not alter the installed application's data. Omit `-Fresh` on later runs to confirm settings persist between launches.

Use `-BuildOnly` to build and verify without opening the app:

```powershell
.\TEST-APP.cmd -BuildOnly
```

## Visual and functional checklist

1. Confirm **More options › About** reports the version in `core\VERSION`.
2. Resize the main window to its minimum size and maximize it. Labels and buttons must remain visible without overlap.
3. Switch Windows between light and dark mode, and change the accent colour, while the app is open. The window, title bar, dropdowns, check boxes and More options menu should follow straight away.
4. Turn on a high contrast theme and confirm text, buttons and fields use its colours.
5. Move the window between monitors with different scaling, or change the display scale. Text and controls should stay sharp and keep their proportions.
6. Press Tab through the main window and the profile editor. Every control should show a focus outline, Enter should export or save, and Esc should close the profile editor.
7. Select **Edit…**, create a custom profile, and select each format in turn. Confirm the file name preview follows the options, Format is switched off without card details, and a duplicate name is rejected.
8. Confirm the profile summary updates after saving and the custom profile persists after restarting the test app.
9. Toggle **Show details** and **Hide details**. The log should appear and the window should resize cleanly.
10. Open **More options** and check every item, including the check marks for refreshing card data and automatic update checks.
11. With MTG Arena open on Decks or Collection, export with **All printings** and **All printings with card details** and confirm the CSV files open correctly. The status line should show the counts, file name, **Open file** and **Show in folder**, and the colour breakdown for the second export.
12. Start an export and select **Cancel**. The status line should say the export was cancelled.
13. Confirm **Open last export**, **Open output folder**, **Collection history** and **Collection dashboard** work after an export.
14. Run an export with a format filter and confirm the file name and rows match the selected format.
15. Select **More options › Check for updates now** and confirm the window stays responsive and the result appears in the status line.
16. Inspect `dist` and confirm it contains exactly both installers, the portable ZIP, `SHA256SUMS.txt`, and `update-manifest.json`. There must not be a separate uninstaller download.
17. Open the portable ZIP and confirm it contains the application but not the installed-app uninstaller.

## Installer check

For the final check, run `dist\MTGA-Collection-Exporter-Offline-Setup-x64.exe`. This uses the normal Windows installation location rather than isolated test data. Confirm the installed application starts, reports the correct version, and can be removed through Windows Installed apps using the bundled uninstaller.

Generated `build` and `dist` folders are ignored by Git and must not be committed.
