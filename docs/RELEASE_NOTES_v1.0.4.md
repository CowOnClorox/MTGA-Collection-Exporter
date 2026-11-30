# MTGA Collection Exporter v1.0.4

This patch makes installing over an existing version more reliable.

## Fixes

- Setup retries replacing the existing installation for up to 10 seconds while Windows or antivirus still holds the old files. Previously it could fail straight away with "Access is denied".
- If the files stay locked, Setup restores the previous version and names the folder to close before running Setup again.

## Downloads

- **Online Setup** downloads and verifies the current offline installer.
- **Offline Setup** contains the application and its uninstaller.
- **Portable ZIP** runs without installation and is removed by deleting its extracted folder.

The tracker daemon is downloaded on first use and is not included in the release packages.
