# Changelog (English)

All notable changes to Mote are documented here. This file mirrors
[CHANGELOG.md](CHANGELOG.md); release notes are generated from both files so
every GitHub Release is bilingual.

## [0.4.11] - 2026-12-07

### Added

- Optional LAN HTTPS: with `MOTE_TLS_CERT` and `MOTE_TLS_KEY`, Mote detects TLS
  handshakes on the same port and redirects plain HTTP requests with 308.
  Cloudflare Tunnel origins and `/healthz` health checks stay available over
  HTTP. Added `scripts/gen-lan-cert.sh` and deployment documentation for
  generating a LAN CA and server certificate.
- The public theme switch is now a three-state menu: **Auto (follow system) /
  Light / Dark**. Auto mode uses a small computer icon and reacts to system
  theme changes in real time.

### Changed

- The setup wizard and admin loading screen now use the paper / terracotta
  theme colours, with corrected three-step progress columns, notice colours and
  token panel spacing.
- Frontend and admin asset versions are now `0.4.11`.

### Fixed

- Generated SVG icons in the admin lacked intrinsic dimensions, making icons
  oversized in media-library placeholders and similar views. `svgIcon()` now
  defaults to `width="16" height="16"`; the file placeholder icon uses 34px.
- Deployment backups now use `umask 077` so backup files are not world-readable.

### Upgrade notes

- No database migration is required.
- No new configuration is required unless LAN HTTPS is enabled. When enabled,
  mount only the certificate directory and never commit the certificate or CA
  private keys.
