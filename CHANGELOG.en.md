# Changelog (English)

All notable changes to Mote are documented here. This file mirrors
[CHANGELOG.md](CHANGELOG.md); release notes are generated from both files so
every GitHub Release is bilingual.

The latest release is **v1.1.3**.

## [1.1.3] - 2026-12-31

### Changed

- Refreshed the admin UI and public website: a calmer Apple-inspired light/dark palette, flatter surface hierarchy and clearer visual feedback, with unified styling for buttons, cards, modals, navigation and form controls. The paired official theme Mote Folio 1.0.6 brings the same visual and motion update.
- Upgraded corners to continuous curvature (`corner-shape: squircle`) across cards, buttons, inputs, brand marks, icon containers and table clipping, with a normal rounded fallback in browsers that do not support it.
- Toned down motion throughout: shorter page and control transition durations, smaller travel, and improved `prefers-reduced-motion` support. Dashboard alert dots are clearer, and table card corners align concentrically with inner clipping.
- Completed font fallback stacks across the admin, website and theme to prevent layout shifts when fonts are missing. Bumped static asset queries to `1.1.3` and the OpenAPI version to `1.1.3`.

### Fixed

- Fixed mismatched curvature between table card corners and inner clipping in the admin; fixed dark-mode contrast and border hierarchy on several controls.
- Fixed mismatched dashboard stat icon sizing and corners, and unclear alert dots.

### Upgrade Notes

1. Upgrading from 1.1.x needs no database migration; public routes and APIs remain compatible.
2. This is a visual and interaction refresh. Static asset queries are bumped to `1.1.3`, so refresh the browser cache after upgrading.
3. Complete bundles, Docker images and the install script still ship the paired official theme Mote Folio 1.0.6 without overwriting existing themes; update it from Admin → System → Themes.

## [1.1.2] - 2026-12-29

### Added

- Pinned official-theme distribution: the release workflow adds a `theme` job that resolves the Mote Folio stable release once per release and verifies the theme ID and SHA-256 of `folio.zip`; complete bundles, Docker images, the Linux one-line installer, offline packages and the retry workflow all use the same version and checksum, and Release Notes automatically name the paired official theme version. `scripts/fetch-theme.sh` adds `--resolve-latest`, and `scripts/package-release.sh` resolves and pins the version once for local packaging too.
- Automatic official-theme seeding on startup: valid themes found in `MOTE_THEMES_SEED_DIR` (multiple directories separated by the OS path-list separator), `themes-seed/` next to the executable, or `themes/` next to the executable are copied into the writable theme directory on startup. Existing themes are skipped by directory name and installed theme ID and are never overwritten; copies use a temporary directory and atomic rename, and failures are logged without blocking startup.
- New `mote theme install [--version <tag>] [--file <zip>] [--dest <dir>]` command: downloads and installs the official theme paired with the current build from GitHub Release for standalone binaries (development builds fall back to latest), supports offline zip files and `--dest`, and reuses server-side theme-package security validation.
- Admin theme update checks: `GET /api/admin/themes/updates` and `POST /api/admin/themes/updates/check` return each installed theme's current version, latest stable release, update availability and check time. A newer version is flagged only on that theme's card and is updated only after admin confirmation — never automatically, and independently of Mote's own update notice.
- The setup wizard adds a Theme step: an existing theme skips the step; otherwise it offers one-click official theme installation, a theme zip upload, or skipping for now and finishing later from Admin → System → Themes.
- The admin theme empty state supports one-click official theme installation, and the public 503 theme-missing guide now gives actionable next steps.
- New complete bundle release assets: `mote-<version>-<os>-<arch>-bundle.tar.gz|zip`, containing the binary, the official `themes/folio/` and a README; Docker images and the install script seed the official theme on first start.

### Changed

- Theme directory lookup keeps the order `MOTE_THEMES_DIR`, writable `themes/` next to the executable, then `themes/` in the data directory; setup and admin theme operations read and write the writable theme directory.
- Updated the website, README and deployment, configuration, theme development, update-check, quick-start and FAQ docs: complete bundles are now the recommended download, with `MOTE_THEMES_SEED_DIR`, `mote theme install`, the pinning policy and theme update-check boundaries documented; synced Chinese/English messages and dictionaries.
- Bumped static asset queries to `1.1.2` and the OpenAPI version to `1.1.2`.

### Fixed

- Fixed the retry release workflow using an old tag's packaging script; fixed nested download buttons and font cache queries on the website; fixed the theme update-check route being matched by `/{id}` first.
- Fixed setup and admin theme management not being able to install the official theme directly in the empty-theme state; fixed the public 503 page only reporting failure without actionable next steps.
- Fixed admin theme card styling and copy, keeping theme settings and theme updates independent.

### Upgrade Notes

1. Upgrading from 1.1.x needs no database migration; public routes and APIs remain compatible.
2. Back up `MOTE_DATA_DIR` and `MOTE_THEMES_DIR` before upgrading. Complete bundles, Docker images and the install script ship the paired Mote Folio release and seed it into the writable theme directory on first start without overwriting existing themes.
3. For standalone binaries, run `./mote theme install` to install the official theme paired with the current build; offline, use `./mote theme install --file folio.zip`.
4. Admin theme management flags newer versions only on the matching theme card and updates only after confirmation; OpenAPI remains the source of truth for the API.

## [1.1.1] - 2026-12-28

### Fixed

- Server-render the active navigation state: page HTML now emits `aria-current="page"` and `.nav-dropdown.is-active` directly. Article pages highlight Home, `/probe` maps to Detection, custom menus support exact matching and child highlighting, same-origin absolute links match, and external links or query strings do not participate. This fixes the nav highlight flashing or appearing late on slow networks before `app.js` loads and hydrates.
- Coordinated first-paint ordering with Mote Folio 1.0.4: the active nav highlight draws on the first frame, while main content fades in one frame later, with support for `prefers-reduced-motion` and the first-visit home Hero; added unit tests for active nav rendering.
- Bumped static asset queries to `1.1.1` and updated the website, OpenAPI, admin UI and related tests.

## [1.1.0] - 2026-12-28

### Added

- Added `internal/lifecycle`, a shared background worker lifecycle manager that can stop and start each module independently; disabling a module waits for in-flight work to exit, leaving no stray goroutines and losing no committed data.
- Added presentation-only models in `internal/model` and executable dependency-direction tests in `internal/arch`, so `go test ./...` enforces that layers only depend downward.
- Added performance and security regression tests covering list queries, import/export, auth rate limiting and outbound request boundaries.

### Changed

- Decoupled the backend architecture: split the monolithic `internal/server` by domain into `httpx`, `sitecfg` and the `redirects`, `probe`, `webhooks`, `monitor`, `media`, `modules`, `notifications`, `links`, `captcha`, `comments`, `indexnow`, `authn`, `newsletter`, `analytics`, `feed`, `favicon`, `themes` and `portability` subpackages, moving about 11,000 net lines out; `cmd/mote` remains the only composition root, and `internal/server/services.go` injects narrow interfaces into subpackages.
- Decoupled `internal/store` as well (models, automatic backup, search sync and lifecycle split out); routes, URLs, public APIs and the database schema remain compatible, with schema migrations at v17 (applied automatically on startup; back up before upgrading).
- Performance: in benchmarks against the real binary with 8 concurrent clients and 500 posts, article-list home p50 dropped from 1914.98 ms to 29.50 ms (~65×), `GET /api/v1/posts` from 26.85 ms to 2.73 ms (~9.8×), and `GET /api/admin/posts` from 25.55 ms to 2.18 ms (~11.7×). Gains mainly come from removing duplicate computations and queries on the request path, lifecycle and cache improvements, list query optimizations, and tag queries such as `ListTags` (benchmark results; actual timings vary by environment).
- Bumped static asset queries to `1.1.0`; updated README, changelogs, configuration and deployment docs, and OpenAPI.

### Security

- Fixed 2 High, 18 Medium and several Low findings from a full security audit, including:
  - Fixed WebDAV backup PUT requests following redirects, which could leak credentials to third parties.
  - Routed outbound HTTP through `internal/safehttp`: cloud metadata and link-local addresses are blocked and redirects are validated hop by hop, covering probe, site monitoring, analytics proxy, webhook, IndexNow, favicon and notification requests.
  - Authentication and sessions: fixed login timing user enumeration, added rate limits to MFA/TOTP-sensitive operations, tightened API key fallback, CSRF protection and rate-limiter memory bounds, required password confirmation when enabling/disabling 2FA, and hardened backup restore and migration validation.
  - Content and subscriptions: prevented encrypted post content from leaking via RSS/IndexNow; hardened comment anti-spam and timing validation; strengthened unsubscribe token checks; fixed concurrent duplicate sends and attempt-count races in the newsletter worker; sanitized notification templates, settings and sensitive fields.
  - Files and imports: hardened media MIME/AVIF content validation and `X-Content-Type-Options: nosniff`; fixed WXR/zip path and charset handling; added cancellation and size limits to content import/export; hardened admin output escaping.

### Fixed

- Fixed WebDAV and automatic backup issues around scheduling concurrency, time zones, cancellation and remote backup pruning.
- Fixed issues in site settings, theme management, probe, site monitoring, analytics, comments, navigation, links, moments, i18n and the AI prompt.
- Fixed search index FTS synchronization and cleanup after content deletion.
- `go test -race ./...` passes; added regression tests for the fixes above.

### Upgrade Notes

1. Bare-binary deployments do not include a default theme: also download the Release asset `folio.zip` (or run `bash scripts/fetch-theme.sh --dest themes`) and extract it to `themes/folio/` (or set `MOTE_THEMES_DIR`); Docker images, the one-command installer and offline packages already include the theme.
2. Back up `MOTE_DATA_DIR` and `MOTE_THEMES_DIR` before upgrading; the database migrates automatically to v17 on startup.
3. If you use a trusted reverse proxy, keep `MOTE_TRUSTED_PROXIES` configured correctly.
4. There are no breaking changes to public APIs (OpenAPI is authoritative).

## [1.0.9] - 2026-12-27

### Changed

- Moved the default theme into its own repository, Mote Folio (`usxs/mote-theme-folio`); the backend repository no longer contains `frontend/` templates. All themes load from the themes directory, stale or `default` `active_theme` values fall back to `folio` or the first usable theme, and public pages return a 503 installation guide when no theme is available while the admin console remains accessible.
- Home Hero is now a theme capability: themes declare a template and boolean setting in `theme.json` under `hero`, and the backend renders `hero.html` through generic SSR when enabled (Mote Folio uses `theme.folio.hero_enabled`). Site-level settings (footer, ICP, pagination, default cover, etc.) stay in admin Site Settings while theme settings only render the active theme's schema.
- Admin theme management now supports one-click official theme updates (reading `repository` / `release_asset` from `theme.json`, downloading the latest GitHub Release and replacing in place while preserving theme settings) and zip upload updates. Deleting the active theme is blocked until another theme is activated, and deleting a theme no longer falls back to a default theme.
- Added `scripts/fetch-theme.sh` to download and safely validate the official theme package (rejecting path traversal, symlinks, oversized files and suspicious compression ratios); installers, offline bundles, Docker images and the release retry workflow now seed or validate the latest `folio.zip` consistently. On first start Docker seeds the official theme package shipped with the image into the `/themes` volume without overwriting existing themes.
- Theme HTML now references backend `fonts.css` through the `{{MOTE_ASSET_VERSION}}` placeholder so backend font upgrades are not frozen by theme caches; updated admin copy, English dictionary, OpenAPI, theme development/frontend/deployment/configuration docs and website; bumped static asset queries to `1.0.9`.

### Removed

- Removed the `frontend/` built-in templates directory, the `FrontendFS` / `FrontendBuiltin` options and related embedded-asset tests.

### Fixed

- Fixed article tags in Mote Folio sitting with no spacing between them.

## [1.0.8] - 2026-12-25

### Fixed

- Fixed custom analytics snippets configured in site settings (`site.analytics`) not being applied on the public site: the snippet is now injected verbatim before `</body>` when rendering public pages, leaving the document untouched when empty; added unit tests for `injectAnalytics`.

### Changed

- Bumped static asset queries to `1.0.8`.

## [1.0.7] - 2026-12-24

### Security

- Fixed client IP spoofing: forwarding headers are no longer trusted by default. Added `MOTE_TRUSTED_PROXIES` (comma- or space-separated IP / CIDR allowlist); only requests from trusted reverse proxies may supply `X-Forwarded-For` (resolved right-to-left, skipping trusted hops) and `X-Real-IP`, preventing forged sources from bypassing IP blocklists and rate limits. `CF-Connecting-IP` is no longer used as a client IP source.
- Fixed unconditional trust of `X-Forwarded-Proto` / `X-Forwarded-Host`: `requestScheme` and the WebAuthn `requestOrigin` helper now honor forwarding headers only when the peer matches `MOTE_TRUSTED_PROXIES`; otherwise the connection TLS state and `Host` header are used, preventing wrong `Secure` cookie decisions and sitemap / feed link poisoning.
- Upgraded the Go toolchain to 1.27.5 to fix standard library vulnerabilities (GO-2026-7037, GO-2026-7038, GO-2026-7039, GO-2026-7049, GO-2026-7051, GO-2026-7052).

### Changed

- Updated README, configuration docs and deployment docs with `MOTE_TRUSTED_PROXIES` guidance for Nginx, Cloudflare Tunnel and Docker Compose; added the variable example to `docker-compose.yml`; bumped static asset queries to `1.0.7`.

## [1.0.6] - 2026-12-24

### Removed

- Removed the topics feature: dropped admin topic management (`/api/admin/topics`, its menu entry and the post editor's topic selector), public `GET /api/v1/topics` and `GET /api/v1/topics/{slug}`, the `/topic/{slug}` frontend page plus its navigation, search, SEO and `sitemap.xml` entries; post payloads and revision snapshots no longer include `topics` / `topic_ids`, the post form and internal link validation no longer support `topic:`, and the `invalid_name` / `description_too_long` error codes were removed; a v16 migration drops the `topics` and `post_topics` tables.

### Changed

- Updated API docs, OpenAPI, configuration docs and bilingual website copy to remove topic references; bumped static asset queries to `1.0.6`.

## [1.0.5] - 2026-12-23

### Changed

- Reworked Cloudflare Turnstile into a click-to-verify invisible verification card for post comments, moment comments and friend-link applications: the form first shows an empty verification box with the "点击右侧方框完成安全验证" prompt, and clicking it runs Turnstile's invisible challenge directly without displaying Cloudflare's default white verification bar. A check appears on success, while failures and timeouts can be retried in the card.
- Removed "免费版" wording from Turnstile settings in the admin UI and bumped static asset queries to `1.0.5`.

### Fixed

- Fixed the Turnstile widget appearing as a checkmark before verification and unified verification states and error messages across post comments, moment comments and friend-link applications.

## [1.0.4] - 2026-12-23

### Added

- Added free Cloudflare Turnstile human verification to comments: site settings now offer "Turnstile" with Site Key / Secret Key fields, the frontend loads the Turnstile script on demand with a flexible widget, and the public comment API validates `captcha_token` (`400 invalid_captcha` for rejected tokens, `503 captcha_unavailable` when siteverify is unreachable). `GET /api/v1/captcha` and comment list `meta` expose the captcha type and site key, and missing keys fall back to the built-in math captcha.

### Changed

- `POST /api/v1/posts/{slug}/comments` and the page comment endpoint accept `captcha_token`; admin comment settings show Turnstile configuration and secret saved state; updated API docs, OpenAPI and configuration docs, and bumped static asset queries to `1.0.4`.

## [1.0.3] - 2026-12-23

### Removed

- Removed related posts: dropped the manual related-posts selector from the post editor, the public `GET /api/v1/posts/{slug}/related` endpoint, `related_ids` from post payloads and `meta.related_posts`, the related-posts section on post pages, and the `post_related` table via a v15 migration; topics remain.

### Added

- Added `Disallow: /` for ClaudeBot, Claude-SearchBot, Claude-User, Claude-Agent, anthropic-ai, Claude-Web, claude-code, claude-cli, claude-desktop, claude-mcp and anthropicbot to `robots.txt`; added `GET /.well-known/tdmrep.json` returning `[{"location":"/","tdm-reservation":1}]`, with matching static files on the official website.

### Changed

- Switched the repository license to MITNC-1.0 and added the no-claude guard repository notice, Claude Code deny configuration, CI guard, and docs robots/TDM files.
- Updated API docs, OpenAPI and Chinese/English website copy to remove related-posts references and document Claude crawler blocking and the TDM reservation; bumped static asset queries to `1.0.3`.

## [1.0.2] - 2026-12-23

### Changed

- Unified heading typography on Smiley Sans across Chinese, Latin text, and numerals instead of using Montserrat separately for English headings. Removed the Montserrat font files and license, and set bundled heading fonts to weight 400 with synthetic weight disabled.
- Connected the official website and documentation site to the shared font stack, fixed mismatched font-family names in error pages, subscription pages, email templates, and the admin SVG, bumped static asset queries to `1.0.2`, and bumped the website stylesheet to `v=6`.

### Fixed

- Fixed English and numeric headings falling back to upright sans-serif instead of matching the oblique Chinese Smiley Sans headings; all headings now use Smiley Sans's built-in Latin and numeric glyphs.

## [1.0.1] - 2026-12-21

### Changed

- Switched the entire project to self-hosted, free-for-commercial-use open-source fonts (all under the SIL Open Font License 1.1): Inter Variable and Noto Sans SC Variable for UI and Chinese body copy, Smiley Sans for Chinese headings, Montserrat Variable for English headings, and Playfair Display Variable plus Noto Serif SC Variable for reading serif text.
- Removed reliance on proprietary system fonts (such as PingFang SC, Songti SC, Microsoft YaHei, and SFMono) across the public frontend, admin console, official website, error pages, subscription pages, and email templates; added bundled license files.
- Added caching rules for bundled font assets and a font copy step in the website build, and bumped frontend/admin static asset queries to `1.0.1`.

### Added

- Added the self-hosted font bundle under `internal/renderassets/static/fonts/` with unicode-range split WOFF2 files, font-face CSS, and OFL license texts; added regression tests for font loading, cache headers, page references, and removal of proprietary font names.
- Documented bundled fonts and theme reuse in `docs/frontend.md`.

## [1.0.0] - 2026-12-21

> 🎉 **Congratulations to Mote on the official V1.0.0 release!** Thank you for every use, piece of feedback, and moment of support along the way — Mote has officially entered 1.0.

### 1.0.0 Highlights

- **Confident content management**: media groups, encrypted backups, recycle bin and 301 redirects, post/page revision history with local drafts, and content export/import (Mote packages and WordPress WXR).
- **More complete publishing tools**: topics and related posts, media ALT text and broken-link checks, stronger comment anti-spam, Webhook notifications, IndexNow, and double opt-in Newsletter subscriptions with campaign delivery.
- **Experience polish**: independently toggleable modules, a unified branded email shell, fixed admin/login/email logos, a public back-to-top button, multi-select tag filters with deselect, and "您的网站名" / "Your Site Name" placeholders.

### Added

- Added custom media groups: UUIDs can be generated automatically or entered as a standard UUID (immutable after creation); the default group UUID is fixed as `default` and can be renamed but not deleted. Public media URLs remain stable flat paths `/media/<filename>`, while groups are used only for admin-side organization.
- Added a group sidebar to the admin media library with create/rename/delete, per-group upload/filter/search/pagination, and multi-select batch moving to a target group.
- Added group selection to all admin upload entry points (defaulting to the default group): media library uploads go to the active group, while editor image upload panels can choose a target group.
- Added `GET/POST /api/admin/media/groups`, `PUT/DELETE /api/admin/media/groups/{id}`, and `POST /api/admin/media/move`; uploads accept `group_id` and media listing filters by `group_id` while omitting it keeps returning all media for older clients.
- Added optional password-encrypted backup downloads using `scrypt` key derivation and chunked AES-256-GCM streaming with integrity checks; legacy unencrypted zips remain importable. Passwords are sent only in request bodies and never written to disk, the database, or logs. Restore now supports uploaded zips, local/auto backup files, and remote HTTPS URLs with per-hop redirect validation and blocks on private, loopback, link-local, metadata, and other non-public addresses; a successful pre-restore snapshot is required first.
- Added a recycle bin for posts, pages, and moments: soft-deleted content keeps its slug and can be restored or permanently deleted, and is excluded from public pages, search, RSS, Sitemap, counts, and previous/next navigation. Default retention is 30 days (`site.recycle_retention_days`, `0` disables automatic cleanup), with batch restore/purge/pin/hide/show for up to 100 items and a clear-all action.
- Added internal 301 redirect management and the `redirects` table: slug changes automatically record and chain redirects with cycle prevention; public `GET/HEAD` requests return 301 while preserving query strings, and the admin UI supports search, pagination, editing, deletion, and hit statistics.
- Added content export/import: exports produce a zip with manifest, original Markdown, reversible frontmatter, and referenced media (encrypted posts skipped and reported by default); imports accept Mote export zips and WordPress WXR (HTML to Markdown, category/tag mapping, optional remote media download with SSRF protection), skip conflicts by default, and report per-item results without rebuilding the full search index.
- Added generic Webhook notifications with delivery history, supporting generic JSON POST, WeCom, DingTalk (signing/keyword), Feishu (signing), and Telegram. Generic requests include an HMAC-SHA256 `X-Mote-Signature`; events cover content publish/update/delete, comments, link review, backup failure/recovery, monitor down/up, and manual tests. Delivery jobs persist across restarts with bounded retries, and public HTTPS is required by default unless private/HTTP access is explicitly enabled in advanced settings.
- Added IndexNow integration (disabled by default): enables a random key served at `/<key>.txt`, asynchronously submits newly public or updated posts and pages, deduplicates queued URLs, retries failures, keeps logs, and supports manually resubmitting all public URLs.
- Added double opt-in Newsletter subscriptions with confirmation and unsubscribe landing pages, one-click unsubscribe, SMTP campaign delivery, retry of failed deliveries without resending sent ones, `List-Unsubscribe` headers, subscriber search/CSV export, campaign preview/test/send, and delivery history. The official theme footer subscription form is off by default and can be enabled with `site.newsletter_form_enabled`.
- Added English admin translations and management UI for the recycle bin, redirects, content import/export, Webhook, IndexNow, and Newsletter, plus public subscription form styles.
- Added post/page revision history: each save records a content snapshot (latest 30 distinct revisions per item), with history browsing and one-click restore; encrypted posts refuse revision restore. Editors also autosave unsaved content to a browser local draft every 60 seconds, which can be restored or discarded after reload or revisit.
- Added topics (curated post collections) and related posts: admins can create, edit, and delete topics, and posts can select multiple topics and manual related posts. Public additions include `/topic/{slug}` collection pages, topic links and related-post sections on post pages, plus `GET /api/v1/topics`, `/api/v1/topics/{slug}`, and `/api/v1/posts/{slug}/related`; related posts fall back to shared tags/categories when none are chosen manually.
- Added media alt text: media lists and upload panels can edit and save image ALT text (up to 200 characters), used automatically for media thumbnails, lightboxes, and post images; added `PATCH /api/admin/media/{id}/alt`.
- Added broken-link checking: Settings → Link checks can toggle scheduled scans, external-link checks, and the interval, run checks immediately, and review results; internal links in public posts and pages are checked every 24 hours by default, while external links are off by default (up to 80 external links per run when enabled). Added `GET /api/admin/link-checks` and `POST /api/admin/link-checks/run`.
- Strengthened comment anti-spam: comment settings now include minimum fill time, rate limit, burst allowance, max links per comment, blocked keywords, and `re:` regular expressions. Comment submissions accept `started_at`; too-fast or over-limit submissions return `429 rate_limited`, keyword hits return `400 blocked_content`, excess links return `400 too_many_links`, and honeypot hits are still silently discarded.
- Added the admin Topics navigation and management page, the Link checks settings tab, and English translations for all new UI strings.

### Changed

- The database upgrade only adds the `media_groups` table and a `media.group_id` reference column, creates the default group, and backfills the group of existing media; it never moves files, changes media URLs, or rewrites references in posts, pages, moments, settings, or navigation.
- Media files for all groups are stored flat in `uploads/` and served at `/media/<filename>`; moving images updates only `media.group_id` in batches, without migrating files or rewriting references, so URLs and file contents stay unchanged before and after a move.
- Simplified the admin media library upload UI: removed the separate drop-zone card and duplicate button, keeping only the single "Upload files" button in the toolbar; drag-and-drop now covers the whole media content area with a temporary group and limits hint, taking no space at rest.
- Deleting media now removes the original and all variant files from disk as well; media serving continues to forbid directory listing and path traversal, returns uncached 404 for unknown or missing files, and keeps same-origin Referer hotlink protection plus `Cross-Origin-Resource-Policy: same-origin`.
- Site favicon, feed image URLs, private-mode protection, and backup/restore all work with flat media storage; admin placeholders plus API and configuration docs were updated.
- Creating, updating, or deleting content now refreshes only the affected search documents, with SQLite FTS triggers keeping the index in sync instead of rebuilding the whole search index on every write; navigation reordering no longer rebuilds search either.
- Bumped frontend and admin static asset versions to `1.0.0` so browsers do not keep using cached assets.
- Added database migrations v12 (recycle bin and 301 redirect columns/tables), v13 (Webhook, IndexNow, and Newsletter tables), and v14 (content revisions, topics, related posts, link checks, and media `alt` column), and updated `API_SPEC.md`, `docs/api.md`, `api/openapi.yaml`, `docs/configuration.md`, and both changelogs.
- Added `site.comment_min_seconds` (default 2, range 0–60), `site.comment_keywords`, `site.comment_max_links` (default 2, 0–20), `site.comment_rate_limit` (default 20, 1–600), `site.comment_rate_burst` (default 5, 1–100), `site.link_check_enabled` (default on), `site.link_check_external` (default off), and `site.link_check_interval_hours` (default 24, 1–168); comment submission and editor forms were extended accordingly.
- Added `site.recycle_retention_days` (default 30, range 0–3650) and `site.newsletter_form_enabled` (default off); Webhook advanced switches `webhook.allow_private` / `webhook.allow_http` default off; IndexNow settings `indexnow.enabled` / `indexnow.key` default off.
- MySQL uses `MEDIUMTEXT` for `newsletter_campaigns.content_md` to match the 256KB campaign body limit.

### Fixed

- Fixed admin upload panel image thumbnails being blocked by the console CSP by allowing same-origin `blob:` sources for images only.
- Fixed tag creation failing under SQLite because it wrote to a non-existent `tags.updated_at` column.
- Fixed the Newsletter campaign delete endpoint allowing non-draft campaigns to be deleted; only drafts can now be deleted.
- Fixed the IndexNow submission payload `host` including a port and the key file possibly being cached, and removed the DNS lookup dependency when saving IndexNow settings.
- Extended demo restrictions to the new recycle-bin bulk/clear writes, redirect writes, backup restore, content import, Webhook writes/tests, IndexNow writes, and Newsletter admin writes.
- Removed a duplicate legacy restore route registration and added automated tests for encrypted backups and restore channels, recycle bin/301 redirects, content export/import/WXR, persistent Webhook retries, IndexNow, and Newsletter.
- Added module management for Webhook notifications, IndexNow, and email subscriptions: all three default to off and can be enabled manually from Modules. Disabling a module hides related navigation/settings, stops its backend jobs, returns 404 for its endpoints, and keeps existing data.
- Removed the standalone "Integrations" admin nav group: Webhook notification settings now live in Settings → Notification settings, and IndexNow lives in Settings → SEO; fixed the IndexNow page rendering blank.
- Switched Newsletter confirmation, unsubscribe, test, and campaign emails to the shared branded email shell with the site logo, site name, description, and copyright footer; campaign bodies embed automatically, so preview, test, and real sends match without hand-written HTML shells.
- Added multi-select tag filters to public list sidebars: click to select, click again to deselect, combine with AND, and persist in the URL across pagination and returning from a post; leaving a list page clears the selection, and empty filtered results provide a clear-filter action.
- Refined admin settings panels and module management: themed segmented controls with active states, cleaned up duplicate backup/restore borders and copy, merged the upload restore flow, improved Newsletter subscriber stats layout/wording, and added missing English translations for new UI strings.
- Fixed the comment anti-spam error code/copy mismatch so keyword/regex hits consistently return `blocked_content`, and fixed media ALT saving and display so thumbnails, lightboxes, and the editor all use the saved ALT text.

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
- **Removed the bundled Sky Blog theme**: the default theme is provided by the themes directory;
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
