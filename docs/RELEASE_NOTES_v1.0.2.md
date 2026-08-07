# MTGA Collection Exporter v1.0.2

This security patch hardens download archive extraction.

## Security

- Reject ZIP entries containing parent-directory traversal components before they can be written to disk.

## Downloads

- **Online Setup** downloads and verifies the current offline installer.
- **Offline Setup** contains the application and its uninstaller.
- **Portable ZIP** runs without installation and is removed by deleting its extracted folder.

The tracker daemon is downloaded on first use and is not included in the release packages.
