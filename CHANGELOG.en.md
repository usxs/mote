# Changelog (English)

All notable changes to Mote are documented here. This file mirrors
[CHANGELOG.md](CHANGELOG.md); release notes are generated from both files so
every GitHub Release is bilingual.

The latest release is **v0.9.15**.

## [0.9.15] - 2026-12-19

### Fixed

- The brand mark at the top-left of the admin, setup wizard, and login views now uses the uploaded site logo; saving site settings refreshes it immediately, and cached logo and favicon values are reused on reload.
- Email template logos no longer sit on a brand-coloured backing cell, so logos with a similar colour remain visible; the initial-letter mark stays as the fallback when no logo is set.
- Category and tag filters in the server-rendered home sidebar can be clicked again to deselect them and return to the previous page.
- Placeholder sample site names now read "Your Site Name" / "您的网站名" instead of "山茶小站".

### Added

- Added a themed back-to-top button to every public page in the bottom-right corner; it appears after scrolling 360px, hides near the top, and respects reduced-motion preferences and mobile safe areas.

### Changed

- Bumped frontend and admin static asset versions to `0.9.15` so browsers do not keep using cached assets.

## [0.9.14] - 2026-12-17

### Fixed

- The footer brand now uses the uploaded site logo. Server rendering hides the initial mark immediately when a logo is configured, the client site-info update keeps both in sync, and a failed logo load falls back to the initial mark.

### Changed

- Bumped frontend and admin static asset versions to `0.9.14` so browsers do not keep using cached assets.

## [0.9.13] - 2026-12-17

### Fixed

- The links page is now reachable even when no public links exist yet; the **Links** entry stays visible in the navigation and footer, showing the application entry and an empty-state hint so site owners can still apply.
- Error pages such as 404 now use the uploaded site logo as the brand mark instead of always showing the site initial; the initial mark remains the fallback when no logo is configured.

### Changed

- Bumped frontend and admin static asset versions to `0.9.13` so browsers do not keep using cached assets.

## [0.9.12] - 2026-12-17

### Fixed

- Fixed the header briefly showing both the site initial mark and the uploaded logo when opening a page: server rendering now hides the initial mark whenever a site logo is configured, instead of waiting for the client site-info request to hide it.

### Changed

- Bumped frontend and admin static asset versions to `0.9.12` so browsers do not keep using cached assets.

## [0.9.11] - 2026-12-17

### Fixed

- Site favicons are now emitted in the server-rendered HTML of the home page and error pages instead of relying on client-side script replacement. Added `/favicon.ico`, `/favicon.png` and `/apple-touch-icon.png` routes that crop and convert configured JPG/PNG/GIF/WebP icons into PNG/ICO formats recognized by Google Search and browsers, with a default raster icon fallback when none is configured.
- Removed client-side overriding of `link[rel="icon"]` so uploaded WebP or SVG icons no longer replace the server-rendered PNG icon, fixing the default globe icon shown in Google Search and Search Console.

### Changed

- Updated the admin Favicon setting hint to describe supported image formats and the default icon behavior.
- Bumped frontend and admin static asset versions to `0.9.11` so browsers do not keep using cached assets.

## [0.9.10] - 2026-12-16

### Fixed

- Fixed table column alignment in article bodies and admin editor previews: `align="center"` / `align="right"` are no longer overridden by base styles.
- Completed the bare-link examples in the Markdown syntax showcase article (added a space after the full-width colon to follow strict GFM autolink boundary rules), synced to the demo site.

### Changed

- Bumped frontend and admin static asset versions to `0.9.10` so browsers do not keep using cached assets.

## [0.9.9] - 2026-12-16

### Added

- Markdown rendering now supports common extended syntax: math (`$...$` and `$$...$$` inline and block formulas rendered with KaTeX), Mermaid diagrams, GFM tables, task lists, strikethrough, autolinks, footnotes, definition lists, emoji shortcodes, typographer punctuation, heading anchors and syntax highlighting (Chroma). Raw HTML continues to be sanitized for safety.
- Math and Mermaid diagrams in admin release notes render on demand when the **Release notes** section is expanded; public posts, admin previews and release notes share local render assets under `/assets/mote/` with no external CDN dependency.

### Fixed

- Fixed the left Markdown pane not being editable in the post editor's **Compare** mode: it now reuses the same content textarea, so typing, undo/redo and toolbar actions keep working while the right pane updates live.

### Changed

- Compare preview now renders math and Mermaid in a hidden buffer before atomically swapping it in, avoiding flicker or half-rendered states while typing; the preview debounce delay is 180ms.
- Bumped the admin static asset version to `0.9.9` so browsers do not keep using cached admin scripts.

## [0.9.8] - 2026-12-16

### Fixed

- Fixed bound mobile devices incorrectly showing an Apple icon in admin: the icon is now derived only from the reported model / OS description (such as `Mote-Android/0.3.6`), without mixing in the generated pairing name.
- Fixed bound mobile devices leaking into the **API keys** list: `api_keys.kind` (`api` / `app`) now separates ordinary API keys from mobile devices, and bound devices are managed via `GET /api/admin/mobile/devices` and `DELETE /api/admin/mobile/devices/{id}`.

### Changed

- Renamed pairing copy in admin **Mobile app** to Mote App, changed bound device names to `App · date time`, and documented the two credential kinds; docs updated accordingly.
- Bumped the admin static asset version to `0.9.8` so browsers do not keep using cached admin scripts.
- **Upgrade note**: the database v9 migration clears legacy `api_keys` (ordinary API keys and old bound devices); recreate API keys and pair the app again after upgrading. Demo mode also blocks the new mobile device endpoints.

## [0.9.7] - 2026-12-16

### Added

- Admin **Login devices** now identifies form factor and OS and shows a matching
  device icon (phone, tablet, foldable, desktop, with Apple / Android badges);
  the current device and the 3 most recent sessions are shown by default, with
  the rest folded behind a count toggle.
- Passkeys, API keys, bound mobile devices and local backup file lists share the
  same collapsible list pattern, folding overflow entries behind a count toggle;
  local backup files grow naturally instead of using a fixed-height scroll area.
- Expired login sessions are cleaned up automatically on startup and login so
  stale sessions do not accumulate.

### Changed

- Unified admin and public form controls: removed floating labels from inputs
  and textareas in favor of top external labels, control and optional hint;
  aligned input, select and textarea heights, radii, focus and disabled states,
  and top-aligned multi-column form grids.
- Unified admin card grids: side-by-side cards share width and height, and the
  dashboard version and system info cards with very different content stack in
  a single column; standardized card headers, action button vertical alignment,
  tabular figures for numeric/time values and long-text overflow protection.
- Long User-Agent strings in the login device list now truncate to a single line
  with the full value available on hover, preventing card layout breakage.
- Bumped the admin static asset version to `0.9.7` so browsers do not keep using
  cached admin scripts.

## [0.9.6] - 2026-12-16

### Added

- Added **Automatic backup** under **Admin → Settings → System**: interval hours
  (1–168), daily or weekly schedules in the site timezone, plus an immediate run
  using the saved configuration.
- Optional automatic upload to WebDAV or S3-compatible storage with connection
  testing and retention (0–100, default 7, 0 disables cleanup), pruning old
  local and remote backups together.
- Optional failure notifications through enabled email / Bark when a backup or
  upload ultimately fails; notifications exclude passwords and secrets, and
  remote credentials are stored server-side and never returned by the API.
- Added a local backup file list with download and delete actions. Demo mode
  shows the automatic backup panel read-only; saving, testing, running and file
  download/delete still return `403 demo_restricted`.

### Changed

- Bumped the admin static asset version to `0.9.6` so browsers do not keep using
  cached admin scripts.

## [0.9.5] - 2026-12-15

### Fixed

- Fixed the Theme settings "Save" button staying in a loading state and
  remaining disabled after a successful save; the success flash now ends
  cleanly and the button becomes clickable again.
- Bumped the admin static asset version so browsers do not keep using cached
  admin scripts.

## [0.9.4] - 2026-12-15

### Added

- Restored the home Hero: the server renders the site title, description and
  logo directly, and first-time visitors see the full title-collapse animation
  that transitions into the post list on scroll.
- Added a "Home Hero" switch under Theme settings, enabled by default; turning
  it off hides the Hero and starts the home page directly with the post list.
- Visitors who have seen the full Hero skip it on later visits, and returning
  visitors hide it via an early inline script to prevent a flash.

### Changed

- Improved mobile Hero animation smoothness by avoiding rebuilds when the
  browser toolbar changes viewport height, and respecting
  `prefers-reduced-motion` with a static Hero.
- Bumped the static asset version to `0.9.4` so browsers do not keep using the
  old `app.js` and `style.css`.

## [0.9.3] - 2026-12-14

### Added

- Added `MOTE_DEMO` demo mode: content editing, comments, image uploads and
  passkeys stay available while server-side guards block site settings, menu,
  themes, account security, backups and notifications. Demo uploads are capped
  at 10 MB; data rollback is handled by the deployment.
- Added an admin site-menu editor for reordering the primary menu, renaming
  items, adding system pages or custom links, and creating dropdown children.
  Home stays first and cannot be hidden.

### Changed

- Setup now uses the fixed `/setup` entry point, and the login page no longer
  links to it. After initialization, `/setup` and the old `/<admin>/setup`
  return 404 while setup APIs return 409.
- Uploads no longer accept PDF; only JPG/PNG/GIF/WebP/AVIF images are allowed.
- Bumped the static asset version to `0.9.3` so browsers do not keep using the
  old `app.js` and `style.css`.

### Fixed

- Empty content pages now return 404: empty friend links, moments, navigation,
  archive, category, tag and out-of-range pagination pages are no longer
  indexed as soft 404s. Empty sections are also removed from the primary menu
  and sitemap. The home page keeps a 200 response with zero posts, but emits
  `noindex` and is omitted from the sitemap.
- Category and tag counts no longer include hidden posts, and the archive no
  longer lists hidden posts, avoiding “count greater than zero, empty list”
  soft 404s.
- Fixed stored `site.seo` payloads without `allow_indexing` being decoded as
  `false`, which could silently add `noindex` to the whole site. The default
  now stays indexable.

## [0.9.2] - 2026-12-13

### Fixed

- Floating labels are now opt-in per form and only used by the comment form;
  friend-link applications, encrypted-post unlock and navigation search keep
  native labels and placeholders instead of overlapping text.
- Unified the search field with a server-rendered icon, input and custom clear
  button, and hid the native webkit clear control. The search page placeholder
  is no longer covered by a floating label.
- Moved friend-link applications to a dedicated `/links/apply` page, with an
  entry button on `/links`, a real form layout, captcha, success state and
  `noindex`; submitting no longer lands on a blank view.
- Fixed the MPA regression where encrypted posts showed only a notice and no
  unlock control. The server now renders the unlock form and JavaScript calls
  the existing `/api/v1/posts/{slug}/unlock` endpoint before injecting content.
- Rebuilt the navigation page with server-rendered icons, collapsible groups,
  link search and a clear button; the archive now uses a year/month timeline
  and the friend-link page uses server-rendered cards.
- Bumped the static asset version to `0.9.2` so browsers do not keep using the
  old `app.js` and `style.css`.

### Tests

- Added coverage for `/links/apply`, the search clear button, pagination
  boundaries and server-rendered error pages.

## [0.9.1] - 2026-12-13

### Fixed

- Restored the theme sidebar on the home, category and tag pages after the MPA
  migration; categories, tags and the “about” card are server-rendered again.
- Fixed the moments timeline markup so dates, times and cards use the expected
  two-column layout. The server HTML is readable on its own; JavaScript only
  enhances the like and comment controls.
- Fixed the detection page rendering as an empty shell: a static, indexable
  shell is served first, then JavaScript loads the live probe data.

## [0.9.0] - 2026-12-12

### Changed

- **Public pages are now a server-rendered MPA**: the home page, posts, pages,
  moments, navigation, archive, search, categories and tags are rendered by Go
  with complete HTML, title, description, canonical, Open Graph, Twitter Card
  and JSON-LD. Theme JavaScript only handles theme switching, menus, comments
  and lightboxes; it no longer fetches first-paint data or replaces `#main`.
- **New theme contract**: a theme root contains `index.html` with
  `<!--seo:start-->...<!--seo:end-->` and `<main id="main">`, plus an optional
  `error.html`. Theme JavaScript no longer renders pages. Rewrote
  `docs/theme-development.md`, `docs/frontend.md` and `docs/offline.md`.
- **Error pages and real status codes**: added an independent error template.
  401, 403, 404, 408, 425, 429, 500, 502, 503 and 504 now return the real HTTP
  status and `X-Robots-Tag: noindex` instead of a 200 “load failed” page. Error
  pages do not load `assets/app.js`.
- **Removed the snapshot fallback**: deleted `/snapshot.json`, the snapshot
  generator and `make snapshot`. `GET /api/v1/snapshot` remains as a public data
  export for backups, migrations and external consumers.
- **Removed the bundled Sky Blog theme**: the default theme stays embedded;
  external themes must follow the new MPA contract. Client-rendered themes need
  migration.

### Fixed

- Fixed Google indexing “加载失败 · StarSpace” as the home page title and
  description: public pages no longer depend on a first-paint API request, and
  error pages are no longer indexable.
- Out-of-range pagination (for example `?page=999`) now returns 404 instead of a
  200 empty list.
- The server injects the site name into the HTML header and footer, so branding
  remains visible with JavaScript disabled.

### Compatibility

- Companion app 0.3.x needs no update; this release does not change
  `/api/admin/*`, `/api/auth/*`, `/api/v1/site` or other endpoints used by the
  app.

## [0.8.7] - 2026-12-12

### Added

- **Theme development guide**: added `docs/theme-development.md` covering the
  theme directory, `theme.json`, settings schema, SSR/SEO injection, frontend
  routes and the public API, with links from the README and docs index.

### Fixed

- **Email notification logo**: switched to an email-safe table layout. The
  fallback initial stays centered in Gmail App, Yahoo Mail and Outlook; an
  uploaded logo keeps its aspect ratio and falls back to the site initial when
  the image fails to load.

## [0.8.6] - 2026-12-11

### Fixed

- Tightened the owner verification badge against the nickname and aligned it to the upper-right, consistently in public and admin comments.

## [0.8.5] - 2026-12-11

### Fixed

- Fixed the admin settings page's **Save settings** button doing nothing by removing leftover validation for pagination fields that moved to theme settings, which threw a JavaScript error on submit.
- Removed the “Reply to moment or visitor comment…” placeholder from the moment reply box.

## [0.8.4] - 2026-12-11

### Fixed

- Moved the owner verification badge to the upper-right of the nickname and enlarged it slightly to 14px, closer to X's verified style.

## [0.8.3] - 2026-12-11

### Fixed

- Reduced the owner verification badge in comments and moved it closer to the nickname.

## [0.8.2] - 2026-12-11

### Added

- **Moment interactions**: moments now support anonymous likes (one per browser, toggleable) and comments. Moment comments reuse the article comment pipeline for moderation, captcha, honeypot, rate limiting and email notifications. The owner can see like, comment and pending counts, expand comments and reply directly from the web admin and the mobile app.
- **Owner verification and nickname protection**: owner replies are auto-approved and show an X-style verified check next to the name on the site, in the admin and in the app. Settings now include an **Owner nickname** (renaming syncs historical owner replies) and a sensitive-nickname blocklist with built-in terms such as `admin`, `webmaster`, `站长` and `管理员`, plus custom entries. Matching ignores case, full-width characters and zero-width characters.
- **Companion app 0.3.0**: the iOS, iPadOS and Android clients show moment like, comment and pending counts and support owner replies.

### Changed

- The admin comment inbox can filter by article or moment and shows the related article title or moment excerpt.
- Comment notification templates now distinguish between articles and moments in their target title and link.

## [0.8.1] - 2026-12-11

### Changed

- **Release pipeline**: the `release` workflow now builds and pushes the
  `linux/amd64` and `linux/arm64` GHCR images for every release tag, and the
  release notes include the matching `docker pull` command. `docker-publish`
  keeps handling `main` builds and manual runs.
- **Theme management**: the switch-theme button now uses the ⇄ icon.

## [0.8.0] - 2026-12-11

### Added

- **Theme settings**: themes can declare a `settings` form in `theme.json`.
  **System → Themes** renders groups, field help and save actions for the
  active theme, with text, textarea, number, boolean, select, URL and color
  fields validated by the backend. Settings are exposed to theme frontends via
  `GET /api/v1/theme` and managed in the admin via
  `GET/PUT /api/admin/theme-settings`.

### Changed

- **Theme management** and **Theme settings** are now one admin page: theme
  listing, installation, switching and active-theme settings live together,
  and the sidebar keeps a single **Theme management** entry.
- Default-theme list pagination, default cover and footer fields moved from
  scattered positions under **Settings** to **System → Themes**. The built-in
  default theme still maps these values back to the existing `site.*` fields,
  so all settings APIs remain compatible.
- `scripts/install.sh` can use a local binary and `themes/` directory next to
  the script. `scripts/package-release.sh` builds local offline installer
  bundles and installable theme zip packages.

## [0.7.1] - 2026-12-11

### Fixed

- **System settings layout**: moved the **Backup & restore** card to the right
  of **Version & updates**. Both cards now share the same width and height, and
  the layout still collapses to one column on mobile.

## [0.7.0] - 2026-12-11

### Added

- **Backup and restore**: **Settings → System → Backup & restore** downloads a
  ZIP containing a consistent database snapshot and the `uploads/` media files.
  An uploaded backup is applied on the next restart, with the previous data kept
  in the data directory. SQLite and MySQL are supported.
- **Linux installer**: added `scripts/install.sh`, which detects `amd64`/`arm64`
  and downloads the matching release, falling back to GitHub proxies when a
  direct connection fails. It supports install/upgrade, uninstall, admin
  username/password changes, disabling 2FA, status, logs, restart and data backup.
- **`mote` shortcut**: the installer registers a `mote` command; run `mote` after
  installation to open the interactive maintenance menu.
- **Admin recovery commands**: added
  `mote admin status|set-username|set-password|disable-2fa` for recovering
  account access without the web admin.

### Security

- Restore archives are validated for paths, symlinks, entry sizes, SQLite
  integrity and database type. A failed restore keeps the existing database and
  media files.
- Changing the admin password or username, or disabling 2FA, invalidates all of
  that admin's existing sessions.

## [0.6.2] - 2026-12-08

### Fixed

- **Pairing dialog closes automatically**: after the phone validates the new
  token for the first time, the admin QR dialog closes itself and refreshes the
  paired-device list; no manual close is needed.
- Added a hint for the automatic close and bumped the admin asset cache version.

## [0.6.1] - 2026-12-08

### Added

- **Mobile device management**: every app pairing key now records the device
  model, IP address and last-access time. **System → Mobile app** lists bound
  devices and can revoke them individually. The app reports its model and OS
  through `X-Mote-Device`; last-access time is refreshed at most hourly.

### Changed

- Moved the Mobile app entry from **Settings → System** to the top-level
  **System** navigation, alongside site information and security settings.

### Fixed

- The pairing scanner now dismisses automatically after a successful scan.
- The mobile pairing page follows the admin design system and bilingual copy.

## [0.6.0] - 2026-12-08

### Added

- **Mobile app pairing**: the admin area under **System → Mobile app** now
  generates a one-time pairing QR code. The new
  `POST /api/admin/mobile/bind` endpoint creates a `write` API key and returns
  the site URL, QR payload, and security notice. The app verifies the key and
  stores it in the Keychain after scanning or manual entry.
- **Standalone iOS admin app**: added the native SwiftUI
  [mote-app](https://github.com/usxs/mote-app) project with QR pairing,
  dashboard, post and moment authoring, comment moderation, media library,
  standalone pages, and navigation management.

### Security

- The pairing endpoint is restricted to an authenticated cookie session. API
  key requests return `403 session_required`, so an existing token cannot mint
  more tokens.
- The key is shown in plaintext only once. The QR code is a super-admin
  credential; revoke a pairing by deleting its API key in the admin area.

## [0.5.0] - 2026-12-08

### Added

- **Modules, themes and links**: added built-in links, probe, site monitoring and
  analytics modules that can be disabled independently; added external theme
  discovery, ZIP installation, hot switching and safe deletion with fallback.
- **Detection page**: the public probe page is now a read-only detection page
  combining server probe status and HTTP 200 site monitoring. It shows probe,
  monitoring or both in tabs depending on enabled modules, with no write actions.
- **Site monitoring**: checks HTTP 200 availability on a configurable interval,
  records latency, status code and errors, and shows 24-hour/7-day uptime plus
  the latest 30 status bars. Admins can run checks immediately and inspect logs.
- **Link review**: public link applications now use the same captcha, honeypot
  and IP rate limiting as comments. Approving or rejecting a link in the admin
  can include a rejection reason and sends an asynchronous email notification.
- **Notification templates**: **Settings → Notifications → Templates** now
  manages five scenes (link approved, link rejected, new comment, comment
  approved, comment reply). Each scene edits the email subject, HTML body and
  Bark title/body/group/icon/sound, with variable help, live preview, save and
  restore-defaults. Real email and Bark deliveries render the database template.
- **Branded email**: responsive table-based email templates with site name, logo,
  status badge, information card and footer links. Defaults support Chinese and
  English and follow the live site identity.
- **Internationalization**: complete runtime Chinese/English switching for the
  public site and admin, applied immediately after saving. The setup wizard
  detects browser `Accept-Language` and system `LANG`, uses the detected language
  for new sites, and still offers a manual language switch.
- **Version and updates**: release notes in **Version & updates** are rendered as
  safe Markdown with light/dark theme support, distinguishing releases,
  prereleases and development builds.
- **Docker and releases**: added a multi-architecture GHCR workflow for
  `linux/amd64` and `linux/arm64` on main, version tags and manual dispatch.
  Images support persistent `/data` and external `/themes`; added bilingual
  release-note generation and `CHANGELOG.en.md`.

### Changed

- The public navigation and page title changed from “Probe” to “Detection”;
  `/detection` is canonical and `/probe` remains compatible.
- Notifications now render database templates instead of hard-coded email;
  comment, link-review and test notifications share the same renderer.
- Default notification templates are generated in the site language. Existing
  templates keep custom content, while legacy brand titles are upgraded to the
  site name.
- Docker images create writable `/data` and `/themes` directories on startup.
- README, deployment docs and release process are synchronized in Chinese and
  English; GitHub Releases use bilingual notes.

### Fixed

- Link applications use the same captcha, rate limiting and honeypot checks as
  comments, with validation on both client and server and clear error messages.
- Notification previews no longer hard-code `Mote`; status text, subject and
  sample data follow the current site name, logo and URL.
- Offline-cache notices and date formatting follow the interface language
  instead of showing Chinese dates in English.
- Markdown release notes filter `javascript:`, `vbscript:` and `data:` URLs to
  prevent XSS.
- Docker image versions are injected from Git tags/`git describe` instead of
  treating the `main` branch name as the version.

### Upgrade notes

- The `notification_templates` table and default templates are created on first
  start; no manual migration is required.
- Existing notification templates are preserved; legacy brand titles such as
  `Mote 通知` are upgraded to `{{site_name}} 网站通知`.
- Docker users should mount both `/data` and the external `/themes` directory and
  include both in backups.
- New installations use the detected browser/system language; existing sites
  keep their current language setting.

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
