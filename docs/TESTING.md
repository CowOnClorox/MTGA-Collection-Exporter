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

1. Confirm the title bar reports the version in `core\VERSION`.
2. Resize the main window to its minimum size and maximize it. Labels and buttons must remain visible without overlap.
3. Open **Profile options**, create a custom profile, and select each legality format in turn.
4. Confirm the profile summary updates after saving and the custom profile persists after restarting the test app.
5. Toggle **Show details** and **Hide details**. The log should appear and the window should resize cleanly.
6. Check the **File**, **Tools**, and **Help** menus, including the checkable metadata-refresh and automatic-update options.
7. With MTG Arena open on Decks or Collection, run Basic and Rich exports and confirm the CSV files open correctly.
8. Confirm **Open last export**, **Open output folder**, History, and Dashboard work after an export.
9. Run an export with a non-Standard legality filter and confirm the filename and rows match the selected format.
10. Trigger a manual update check and confirm the window remains responsive while the check runs.
11. Inspect `dist` and confirm it contains exactly both installers, the portable ZIP, `SHA256SUMS.txt`, and `update-manifest.json`. There must not be a separate uninstaller download.
12. Open the portable ZIP and confirm it contains the application but not the installed-app uninstaller.

## Installer check

For the final check, run `dist\MTGA-Collection-Exporter-Offline-Setup-x64.exe`. This uses the normal Windows installation location rather than isolated test data. Confirm the installed application starts, reports the correct version, and can be removed through Windows Installed apps using the bundled uninstaller.

Generated `build` and `dist` folders are ignored by Git and must not be committed.
