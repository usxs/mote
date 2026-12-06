# Changelog

All notable changes to Mote are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project aims
to use [Semantic Versioning](https://semver.org/).

## [Unreleased]

### Added

- The admin console mount path is configurable with `admin_path` in
  `config.json` or `MOTE_ADMIN_PATH` (default `/admin`). The console and its
  assets are served directly from the configured prefix without redirects; the
  legacy `/admin` route is handled as an ordinary unmatched path (usually
  404, or 401 under the private-site guard) instead of advertising the new
  location. Admin APIs remain at `/api/admin/*`.

### Changed

- Mote now uses a single origin for pages, admin, API, media and RSS. The
  Cloudflare Pages bundle, frontend ZIP download, split frontend/backend
  settings and the fourth setup step were removed. `www.starspace.cc` points
  directly at the Cloudflare Tunnel that serves the Go process.
- Public pages are server-rendered by the same process, with per-page
  canonical/OG metadata, RSS autodiscovery, article bodies and real 404 status.

### Fixed

- Post and page slugs containing dots (for example
  `分享一个-.cc-域名`) are served as documents instead of being mistaken for
  static assets and rejected with 404.
- Public frontend assets use a new `0.4.9.1` cache-busting query so browsers
  and the edge do not keep serving the immutable 0.4.9 script after the post
  editor and admin filter changes.

## [0.4.9] - 2026-12-05

### Fixed

- The public frontend now waits up to 8 seconds for API GET requests instead of
  2.5 seconds, so slow Cloudflare Tunnel responses no longer fall back to stale
  offline content.
- Offline mode probes the API every 15 seconds and immediately when the tab
  becomes visible again, automatically reloading once the backend recovers.
- Frontend assets now use the 0.4.9 version query, bypassing the stale immutable
  cache of the 0.4.8 `config.js`.

### Changed

- Documentation now states that the admin console is served by Mote on the
  same origin as the public site.

## [0.4.8] - 2026-12-05

### Fixed

- Public posts rendered `content_html` images with root-relative `/media/...`
  paths. The former split deployment could load them from the frontend origin
  and show the SPA fallback instead of the image; single-origin hosting resolves
  them against the Mote process.
- RSS feeds now include full `content:encoded` bodies, with absolute
  `/media/...` URLs for readers that do not resolve them against the feed.

## [0.3.0] - 2026-12-03

### Added

- Whole-post encryption with AES-256-GCM and scrypt; passwords are never stored.
  Public post responses expose only a lock state and hint, and unlock through
  `POST /api/v1/posts/{slug}/unlock`.
- Hidden posts that stay out of public lists, detail pages, neighbors and search.
- Admin preview endpoint and a three-view Markdown editor (write, preview,
  compare) with a formatting toolbar and keyboard shortcuts.
- Warm paper/ink/terracotta visual system shared by the admin and public frontend.

### Changed

- Binary checkboxes are now switches; selects remain native selects.
- Login and dashboard are quieter and more editorial.
- Media, comment and settings pages use the refreshed visual language.

## [0.2.0] - 2026-12-03

### Added

- SQLite FTS5 search with trigram indexing, CJK substring support, BM25 ranking
  and a LIKE fallback for short queries and MySQL.
- SMTP and Bark notifications for new comments, approvals and replies.
- Automatic responsive WebP variants (320/640/1280/2560) with original uploads
  discarded for supported raster images.

## [0.1.0] - 2026-12-02

First public-ready baseline of the rewritten Mote codebase.

### Added

- Go single-binary backend with embedded admin console and public frontend.
- First-run setup wizard: site identity, SQLite/MySQL selection and admin
  account. (The old fourth step that downloaded a separate frontend bundle has
  since been removed.)
- SQLite (pure Go, CGO-free) and MySQL support with automatic migrations.
- Content model: posts (Markdown, tags, categories, drafts, pinning), pages,
  moments, media library, threaded comments with moderation, and navigation
  groups/items.
- Public API under `/api/v1`, admin API under `/api/admin`, cookie sessions,
  bcrypt passwords, CSRF protection, rate limiting, and scoped API keys.
- Bookmark navigation with collapsible groups and icon fallback:
  custom icon → site `favicon.ico` → name initial.
- RSS feed, sitemap, robots.txt, OpenAPI 3.1 contract and an AI-ready frontend
  prompt at `/api/v1/ai-prompt.md`.
- Update checker against GitHub Releases of `usxs/mote`.
- Official Docker image, Compose file, Makefile, CI and multi-platform release
  workflows.
- Bilingual README and a MkDocs documentation site.
