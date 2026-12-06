# Changelog

All notable changes to Mote are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project aims
to use [Semantic Versioning](https://semver.org/).

The latest release is **v0.4.9**.

## [0.4.9] - 2026-12-06

### Added

- Admin console mount path can now be changed from
  **设置 → 安全设置 → 管理员入口**. Changing it requires the current password
  and, when enabled, a TOTP or recovery code. The previous path is persisted as
  a retired path and immediately returns HTTP 401 before any admin page or
  middleware runs. No redirect is issued and the new path is not disclosed to
  unauthenticated requests.
- The security settings page shows the active console path, warns that the old
  path stops working, and offers a direct link to the new path after a
  successful change.
- The version panel now reports the running channel (release, prerelease or
  development), the core version, the latest formal GitHub Release, its
  publication time and release notes. Manual update checks are available, and
  cached results use a six-hour TTL (ten minutes after a failed request).
- `scripts/release-notes.sh` extracts the matching CHANGELOG section for a
  release tag.

### Changed

- Version detection now compares semantic-version cores. A development build
  such as `0.4.6-29-gf9b962b` is no longer treated as older than the formal
  `0.4.6` release. A prerelease with the same core is still offered the stable
  release, while a newer formal release correctly produces an update notice.
- GitHub update checks accept only complete formal tags (`v1.2.3` or `1.2.3`).
  Draft/prerelease releases and malformed tags are not presented as updates.
  API timeouts, rate limits, HTTP errors and unparseable responses set an error
  state with `has_update = false` instead of falsely reporting an update.
- The release workflow now runs `go vet` and the full test suite before
  building, refuses tags that are not stable `vMAJOR.MINOR.PATCH` versions,
  refuses a tag without a matching CHANGELOG section, and creates the GitHub
  Release body from that section. Ordinary commits do not trigger a release.
- The home Hero is now a one-time welcome. A localStorage marker records that
  the visitor has seen it, so refreshes, history navigation, the logo, the Home
  link, new tabs and browser restarts do not replay it. The marker is written
  as soon as any real page renders, and a small pre-paint guard prevents the
  server-rendered list from flashing before the Hero is mounted. Clearing site
  data restores the welcome.
- Mote now uses a single origin for pages, admin, API, media and RSS. The
  Cloudflare Pages bundle, frontend ZIP download, split frontend/backend
  settings and the fourth setup step were removed.
- Public pages are server-rendered by the same process, with per-page
  canonical/OG metadata, RSS autodiscovery, article bodies and real 404 status.

### Fixed

- The false “发现新版本 0.4.6” notice on an already-current `0.4.6-29-g…`
  deployment, caused by comparing a git-describe suffix as a SemVer
  prerelease.
- The Hero appearing again after every direct visit or refresh of the home
  page, and the server-rendered post list flashing before the Hero appeared.
- The previous admin mount returning 404 after a path change; retired paths
  now return 401 with no `Location` header, no admin HTML and no API payload.
- Post and page slugs containing dots (for example `分享一个-.cc-域名`) are
  served as documents instead of being mistaken for static assets.
- The public frontend waits up to 8 seconds for API GET requests instead of
  2.5 seconds, so slow tunnel responses no longer fall back to stale content.
- Offline mode probes the API every 15 seconds and when the tab becomes
  visible again, reloading automatically once the backend recovers.
- Public frontend and admin assets use the `0.4.9.3` cache-busting query.

### Security

- Custom admin paths are normalized and length-limited; empty paths, query
  strings, fragments, backslashes, traversal segments, encoded separators,
  control characters and non-ASCII paths are rejected.
- Reserved routes and their prefixes are rejected case-insensitively, including
  `/api`, `/post`, `/posts`, `/login`, `/settings`, `/assets`, `/uploads`,
  `/sitemap.xml` and other public endpoints. `/admin` remains valid only as the
  default console entry.
- Changing the console path requires a browser session, CSRF validation, the
  current password and a second factor when enabled. The new path is written
  atomically to `data/config.json`; the in-memory router is swapped only after
  the write succeeds.
- `MOTE_ADMIN_PATH` still takes precedence and locks changes in the UI.
- The repository's offline snapshot is now a sanitized, empty placeholder
  rather than a copy of a live site. Production content is no longer committed
  to the public repository.

### Upgrade notes

- No database schema migration is required.
- `frontend/snapshot.json` in this repository is intentionally empty. Operators
  who want a full offline fallback should generate their own snapshot from
  their instance with `make snapshot` and build that artifact, without
  committing the generated content.
- `data/config.json` gains an optional `retired_admin_paths` array. Older
  versions ignore it; newer versions use it to keep old console paths at 401
  across restarts.
- Existing installations keep `/admin` unless the path is changed explicitly.
  After a change, update bookmarks and any external links to the console.
- The admin API remains at `/api/admin/*` and keeps its own authentication and
  authorization checks.

## [0.4.6] - 2026-12-04

Tagged release. The GitHub Release for this version links to the commit range;
no curated changelog entry was recorded at the time.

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
