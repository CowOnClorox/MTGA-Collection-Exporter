# Publishing to GitHub

Repository: `https://github.com/CowOnClorox/MTGA-Collection-Exporter`

## Repository settings

Under **Settings**:

1. Enable **Issues** and **Discussions** if desired.
2. Enable private vulnerability reporting under **Security → Code security and analysis**.
3. Enable Dependabot alerts and security updates.
4. Enable secret scanning and push protection when available.
5. Keep the `main` branch rule requiring CI before merging.
6. Keep GitHub Actions workflow permissions at **Read repository contents** by default. The release workflow requests write access only for release creation.

## Prepare a release

1. Update the single version in `core/VERSION`, add the release to `CHANGELOG.md`, and create matching `docs/RELEASE_NOTES_vX.Y.Z.md`.
2. Run `.\TEST-APP.cmd -Fresh` and complete `docs/TESTING.md`.
3. Commit the release changes, merge them to `main`, and pull the updated `main` branch.
4. Create and push a matching tag:

```powershell
$Version = (Get-Content .\core\VERSION -Raw).Trim()
git tag -a "v$Version" -m "MTGA Collection Exporter v$Version"
git push origin "v$Version"
```

The release workflow builds, verifies, and publishes:

- `MTGA-Collection-Exporter-Online-Setup-x64.exe`
- `MTGA-Collection-Exporter-Offline-Setup-x64.exe`
- `MTGA-Collection-Exporter-Portable-x64.zip`
- `SHA256SUMS.txt`
- `update-manifest.json`

The application and uninstaller executables are staged outside `dist`; the uninstaller is bundled inside the offline installer rather than published separately. The portable ZIP is removed by deleting its extracted folder. GitHub also supplies source archives automatically.

## Manual release

Run:

```powershell
.\TEST-APP.cmd -BuildOnly
```

The wrapper bypasses the local PowerShell execution policy for that process only. The build verifies required assets, portable contents, checksums, the update manifest, and Windows file versions. Then open **Releases → Draft a new release**, create the tag matching `core/VERSION`, attach the files from `dist`, and publish.

## Signing

The supplied binaries are unsigned. For a professional public release, obtain a code-signing certificate and sign each executable after building but before calculating checksums or creating the installer payload.
