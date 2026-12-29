<p align="center">
  <img src="docs/assets/logo.svg" alt="Mote" width="96">
</p>

<h1 align="center">Mote</h1>

<!-- no-claude-badge:start -->
<p align="center">
  <a href="https://github.com/usxs/mote/releases/latest"><img src="https://img.shields.io/github/v/release/usxs/mote?label=release&color=9B3520" alt="Latest release"></a>
  <img src="https://img.shields.io/github/go-mod/go-version/usxs/mote?label=go&color=00ADD8" alt="Go version">
  <a href="https://github.com/usxs/mote/pkgs/container/mote"><img src="https://img.shields.io/badge/ghcr.io-usxs%2Fmote-2496ED?logo=docker&logoColor=white" alt="Docker image"></a>
  <a href="./LICENSE"><img src="https://img.shields.io/badge/License-MITNC--1.0-dc2626.svg" alt="License: MITNC-1.0"></a>
  <a href="./CLAUDE.md"><img src="https://img.shields.io/badge/Anthropic_Claude-Prohibited-111827.svg" alt="Anthropic Claude: Prohibited"></a>
</p>
<p align="center">
  <img src="https://img.shields.io/badge/platform-Linux%20%7C%20macOS%20%7C%20Windows-4B5563" alt="Platforms">
  <a href="https://www.mote.blog"><img src="https://img.shields.io/badge/website-mote.blog-9B3520" alt="Website"></a>
  <a href="https://www.mote.blog/docs/"><img src="https://img.shields.io/badge/docs-mote.blog%2Fdocs-4B5563" alt="Docs"></a>
</p>
<!-- no-claude-badge:end -->

> A lightweight self-hosted site for a serious blog, everyday moments and useful links.

Mote is a build-free content system served by a single Go backend binary: SQLite by default (MySQL optional), Markdown rendered on the server, and a plain HTML/CSS/JS admin console and public themes served by the same process on the same origin. Frontend themes live in an external theme directory and load at runtime.

It is for people who want to keep writing for years without maintaining a frontend toolchain: start a container, run the one-command installer, or download the backend binary and install a theme, finish the web wizard, and start writing.

<p align="center"><a href="README.md">中文 README</a> · <a href="https://www.mote.blog/docs/">Documentation</a> · <a href="api/openapi.yaml">API contract</a> · <a href="https://github.com/usxs/mote/releases">Releases</a></p>

## Table of contents

- [Highlights](#highlights)
- [Screenshots](#screenshots)
- [Stack](#stack)
- [Quick start](#quick-start)
- [Native iOS app](#native-ios-app)
- [Configuration](#configuration)
- [Setup flow](#setup-flow)
- [Admin entry](#admin-entry)
- [Modules and themes](#modules-and-themes)
- [Notification templates and bilingual UI](#notification-templates-and-bilingual-ui)
- [Versions and updates](#versions-and-updates)
- [Data and backups](#data-and-backups)
- [Deployment](#deployment)
- [Release process (maintainers)](#release-process-maintainers)
- [Development](#development)
- [Repository layout](#repository-layout)
- [API and AI](#api-and-ai)
- [Contributing and support](#contributing-and-support)
- [License](#license)

---

## Highlights

### Writing and content

- Manage **posts, pages, moments, categories, tags, media, comments and navigation** in the browser.
- Markdown editor with **write / preview / compare** views, a formatting toolbar, shortcuts, and drag/paste image uploads; supports GFM extensions, math, Mermaid diagrams and syntax highlighting.
- Posts support drafts, pinned posts, hidden posts, scheduled publication, excerpts, covers, tags and whole-post encryption.
- Uploads automatically generate 320 / 640 / 1280 / 2560 px wide WebP variants; originals are not kept long-term.
- Comments support moderation, replies, IP blocking, blocking comments that use the owner's nickname or sensitive nicknames, plus SMTP / Bark notifications with editable templates.
- Moments support anonymous likes (which can be canceled) and comments; the owner can reply from the admin, and replies show a verified badge on the public site, in the admin and in the app.
- SQLite FTS5 + trigram indexing; Chinese text can be searched by substring, while short queries and MySQL fall back to `LIKE`.

### Reading and site experience

- Responsive home, post detail, category/tag, archive, search, moments timeline, standalone pages and bookmark navigation.
- Per-page title, description, canonical, Open Graph, Twitter Card and Article/Breadcrumb JSON-LD.
- Paged sitemap, RSS and robots.txt; search-engine verification and indexing controls in the admin.
- Reduced-motion support (`prefers-reduced-motion`).

### Modules, themes and links

- **Built-in module switches**: links, probe, site monitoring and analytics are on by default and can be disabled individually in **Admin → System → Modules**. Disabling hides the sidebar and public navigation entries, and the related pages and APIs return 404. The monitoring scheduler cancels in-flight checks and waits for them to finish, then resumes automatically when re-enabled, so nothing is left running in the background.
- **Swappable themes**: public themes live in an external themes directory. The official theme **Mote Folio** is maintained in its own repository ([usxs/mote-theme-folio](https://github.com/usxs/mote-theme-folio)), so frontend releases do not require a backend upgrade. Docker images, the one-command installer, offline packages and cross-platform complete bundles ship the official theme; only bare-binary deployments need to install a theme separately. Themes in `themes/<theme-id>/` are discovered automatically. The final step of the setup wizard can install the official theme in one click or accept an uploaded `.zip` when no theme is present. **System → Themes** also offers a one-click official install in its empty state, plus live switching, `.zip` install/update, one-click updates for official themes that declare a GitHub repository, deleting non-active themes and configuring the active theme's settings on one page, with no restart. At least one theme must stay enabled; when no usable theme exists, public pages return 503 with instructions to install or enable a theme in the admin, while the admin stays available to upload or activate one. Site-level settings such as pagination, default cover and footer remain under site settings.
- **Link directory**: the public `/links` page lists approved links and provides an application form with captcha, rate limiting and a honeypot. The admin can filter by status, approve, reject, edit, reorder and add links. Public APIs only return approved entries and never expose the owner's email.
- **Avatar fallback**: when a link icon is empty or fails to load, Mote shows a themed letter avatar that supports Chinese, English and emoji.

### Detection and analytics

- **Detection section**: the public `/detection` page (the old `/probe` URL still works) shows probe server status and site monitoring in a read-only view with no write actions. **Detection** in the admin sidebar contains probe configuration and site monitoring. Monitors send requests at a custom interval with a timeout and User-Agent, treat only HTTP 200 as healthy, and record status code, latency and errors. Manual checks, 24-hour/7-day uptime and status bars are included. Logs are kept for seven days.
- **Umami traffic dashboard**: the backend proxies the Umami API with a five-minute in-memory cache and supports either an API token or username/password login. Credentials stay on the server and are never returned to the public site or public APIs. If Umami is not configured or a request fails, the dashboard shows a clear message and prefers cached data.
- **Local data charts**: posts, words, categories, tags, comments, links and views, plus publishing trends, category share, popular tags, popular posts, comment leaders and active commenters are aggregated from the local database. Charts use inline SVG with no third-party CDN.
- **Availability overview**: reuses monitor data to show overall uptime, average latency and status bars, with an optional external Uptime Kuma status-page JSON URL.

### Security and operations

- Single-origin deployment: pages, admin, API, media and RSS need no CORS or second domain.
- bcrypt passwords, CSRF checks, login rate limits, session management, TOTP two-factor authentication, recovery codes and WebAuthn passkeys.
- Scoped read-only/read-write API keys for scripts and external tools.
- **Custom admin entry**: the default is `/admin`; change it in **Settings → Security → Admin entry**. Changing it requires the current password and, when 2FA is enabled, a TOTP code or recovery code. The old entry immediately returns HTTP 401, with no redirect and no hint about the new address.
- Update checks only use formal GitHub **Releases**; release, prerelease and development builds are distinguished, and git commits or development builds are never mistaken for a newer version. Release notes are rendered as safe Markdown in the admin and adapt to light and dark themes.
- **Unified notification templates**: **Settings → Notifications → Notification templates** edits the email subject, HTML body and Bark title/body/group/icon/sound for five scenes: link approved, link rejected, new comment, comment approved and comment reply. Built-in branded responsive email layouts support placeholders, live preview and one-click reset.
- **Chinese/English interface**: the public site, admin console and setup wizard switch between Chinese and English immediately. During setup Mote reads the browser `Accept-Language` first and falls back to server `LANG` / `LC_ALL` to choose the wizard and default site language. The English language pack is embedded in the binary and needs no external CDN or translation service.
- **Architecture and security**: the backend is split into domain subpackages enforced by dependency tests in `internal/arch`; v1.1.0 improves home and list query performance and fixes the findings of a full security audit. See [CHANGELOG](CHANGELOG.md).

## Screenshots

| Home | Post detail |
| --- | --- |
| ![Post list](docs/screenshots/home.png) | ![Post detail](docs/screenshots/post.png) |

| Admin dashboard | Post editor |
| --- | --- |
| ![Admin dashboard](docs/screenshots/admin-dashboard.png) | ![Post editor](docs/screenshots/admin-editor.png) |

| System settings and version panel | Security settings and admin entry |
| --- | --- |
| ![System settings](docs/screenshots/admin-settings.png) | ![Security settings](docs/screenshots/admin-security.png) |

| Mobile home | Mobile post |
| --- | --- |
| ![Mobile home](docs/screenshots/mobile-home.png) | ![Mobile post](docs/screenshots/mobile-post.png) |

## Stack

| Layer | Implementation |
| --- | --- |
| Backend | Go 1.27+, standard `net/http`, single backend binary + external theme directory |
| Database | SQLite (`modernc.org/sqlite`, default, CGO-free) or MySQL |
| Frontend | Plain HTML / CSS / JavaScript, themes loaded at runtime from the theme directory; no framework, build step or CDN |
| Admin | Embedded static SPA, packaged with `go:embed` |
| Markdown | `goldmark` |
| Media | `golang.org/x/image` + `gen2brain/vpx` for WebP variants |
| Auth | bcrypt, TOTP, WebAuthn, HttpOnly sessions, CSRF, API keys |
| Search | SQLite FTS5 + trigram (`LIKE` fallback for short queries and MySQL) |
| Releases | GitHub Actions multi-platform builds + GitHub Release + GHCR images |

## Quick start

### Docker (recommended)

```bash
docker run -d --name mote \
  -p 8787:8787 \
  -v mote-data:/data \
  -e TZ=Asia/Shanghai \
  ghcr.io/usxs/mote:latest
```

Open <http://localhost:8787/>. The first visit redirects to the fixed setup entry at <http://localhost:8787/setup>. `ghcr.io/usxs/mote` publishes `linux/amd64` and `linux/arm64` images with version, `latest` and `sha-*` tags.

The image ships with the official Mote Folio theme and seeds it into `/themes` on startup without overwriting existing themes. Mount a dedicated theme volume at `/themes` so admin-updated theme files and uploaded themes persist:

```bash
docker run -d --name mote \
  -p 8787:8787 \
  -v mote-data:/data \
  -v mote-themes:/themes \
  -e TZ=Asia/Shanghai \
  ghcr.io/usxs/mote:latest
```

`MOTE_THEMES_DIR` defaults to `/themes` in the image; you can still set another container path explicitly. Back up the theme directory separately from site data.

Or use the Compose file in this repository:

```bash
docker compose up -d
```

The image runs as the non-root user `mote` (uid/gid `10001`) by default. When bind-mounting a host directory, set `user: "<uid>:<gid>"` in Compose and make the directory owned by the same user; see [Bind mounts and directory permissions](docs/deployment.md#绑定挂载与目录权限) (Chinese).

### One-command install (Linux)

Run one command on a Linux server. The script detects `amd64`/`arm64`, downloads the matching release and configures systemd, falling back to GitHub proxies if a direct connection fails:

```bash
curl -fsSL https://raw.githubusercontent.com/usxs/mote/main/scripts/install.sh -o /tmp/mote-install.sh && sudo bash /tmp/mote-install.sh
```

After installation, run `mote` to reopen the install and maintenance menu: install/upgrade, uninstall, change the admin username/password, disable 2FA, inspect status and logs, restart, and back up data. The defaults are `/opt/mote` for the install, `/var/lib/mote` for data and `mote` for the systemd service; override them with `MOTE_INSTALL_DIR`, `MOTE_DATA_DIR`, `MOTE_PORT`, `MOTE_VERSION`, `MOTE_PROXIES` and `MOTE_COMMAND`. See the [deployment guide](docs/deployment.md#二进制--systemd不使用-docker) for non-interactive usage.

If `raw.githubusercontent.com` is unreachable, prefix the URL with a proxy, for example `https://ghproxy.net/https://raw.githubusercontent.com/usxs/mote/main/scripts/install.sh`.

The installer seeds the matching `folio.zip` from the same Mote release into the theme directory. Setting `MOTE_THEME_REPO`, `MOTE_THEME_VERSION` or `MOTE_THEME_ASSET` (or `MOTE_THEME_CUSTOM=1`) switches to the theme repository instead. A download failure does not block the backend install; upload or update the theme later from the admin. Run `scripts/package-release.sh` locally to build offline packages and complete platform bundles: it resolves the latest stable official theme once at build time and bundles `themes/`, and `install.sh` prefers a binary next to it and copies bundled themes on first install without overwriting existing ones.

### Complete bundle

Download the complete bundle for your platform from [Releases](https://github.com/usxs/mote/releases). One archive contains both the backend binary and the official `themes/folio/` theme, ready to run after setup:

```bash
tar xzf mote-<version>-linux-amd64-bundle.tar.gz
cd mote-<version>-linux-amd64-bundle
./mote
```

On Windows, download `mote-<version>-windows-amd64-bundle.zip`, extract it and run `mote.exe` inside the folder. The default listen address is `:8787`, and the first visit redirects to `http://localhost:8787/setup` for the setup wizard. To upgrade, replace only the binary and keep `themes/` and your data directory (default `./data`).

Advanced option: if you only need a bare binary, download the standalone binary and use its built-in `mote theme install` command to download and install the official theme (installed to `themes/folio/` next to the binary by default; theme directory lookup matches the server: `MOTE_THEMES_DIR` > writable `themes/` next to the binary > data directory `themes/`):

```bash
chmod +x mote-linux-amd64
./mote-linux-amd64 theme install
MOTE_DATA_DIR=./data ./mote-linux-amd64
```

Offline, download `folio.zip` from Releases and install the local archive (`--file` accepts any valid theme ID and takes precedence over `MOTE_THEME_ZIP`; `--dest DIR` sets the theme root and installs to `DIR/<theme-id>`):

```bash
./mote-linux-amd64 theme install --file folio.zip
./mote-linux-amd64 theme install --file my-theme.zip --dest /opt/mote/themes
```

The Windows standalone binary is `mote-windows-amd64.exe`; run `mote.exe theme install` there with the same `--file` and `--dest` options. The backend no longer embeds a default theme, so bare-binary deployments must provide one; without a usable theme, public pages return 503 while the admin stays available to upload and switch themes. `mote theme install` downloads `folio.zip` from the official `usxs/mote-theme-folio` repository by default; override with `--version`/`--repo`/`--asset` or the matching `MOTE_THEME_*` variables, and configure download proxy prefixes with `MOTE_PROXIES`. If the download fails, check connectivity, set a proxy or use `--file folio.zip`. `scripts/fetch-theme.sh` remains in the source repository for running from source, installer scripts and maintainer tooling.

### From source

```bash
CGO_ENABLED=0 go build -trimpath -o mote ./cmd/mote
bash scripts/fetch-theme.sh --dest themes
MOTE_DATA_DIR=./data ./mote
```

Or:

```bash
make build        # ./bin/mote, version from git describe
bash scripts/fetch-theme.sh --dest themes
make run          # development run with ./data
```

Go 1.27+ is required. The frontend and admin are plain static assets; Node.js, npm and bundlers are not needed. Frontend themes are loaded at runtime from `themes/`.

## Native iOS app

The native SwiftUI admin app is maintained separately at [usxs/mote-app](https://github.com/usxs/mote-app). It targets iOS 17+, uses Swift 6, Swift Charts, VisionKit, PhotosUI, and WebKit with no third-party dependencies, and supports a single site in portrait iPhone layout under bundle ID `com.usxs.mote.ios`.

Phases 1–4 are complete:

- The admin area under **System → Mobile app** creates a one-time pairing QR code. After scanning it, the app calls `/api/auth/me` with `X-API-Key` to verify `write` scope and stores the key in the Keychain.
- Dashboard (stats, insights, shortcuts), post list and filters, Markdown editor, server-side preview, cover/body image upload, and moment publishing.
- Comment moderation: status filters, detail view, approve/spam/reject/delete, owner replies and swipe actions; the tab shows a pending badge. Each comment is labeled with its post or moment.
- Moment interactions: like count, comment count, pending count, comment list and owner replies, with a verified badge on owner replies.
- Full media library: thumbnail grid, search, pagination, photo upload with JPEG conversion, detail view, copy link/Markdown, and delete.
- Standalone pages and navigation management: page list/editor/delete, plus nav group/item CRUD and up/down reordering.
- Images are resized and converted to JPEG on-device before upload; private media is loaded through the authenticated `AuthorizedAsyncImage` component, and media inside the Markdown preview uses a custom URL scheme that adds `X-API-Key`.

See the [mote-app README](https://github.com/usxs/mote-app#readme) for build and usage instructions.

A pairing QR code is a super-admin credential. Do not share or save it; keep paired devices secure and delete the corresponding API key in the admin area to revoke access.

## Configuration

Common environment variables:

| Variable | Default | Purpose |
| --- | --- | --- |
| `MOTE_DATA_DIR` | `./data` | Data directory with config, SQLite database and uploads |
| `MOTE_LISTEN` | `:8787` | HTTP listen address |
| `MOTE_ADMIN_PATH` | `/admin` | Admin entry; when set, the UI cannot change it |
| `MOTE_DB_DRIVER` | `sqlite` | `sqlite` or `mysql` |
| `MOTE_DB_DSN` | empty | MySQL DSN |
| `MOTE_UPDATE_TOKEN` | empty | Optional GitHub token for a higher API limit |
| `MOTE_SETUP_TOKEN` | empty | Optional setup-wizard access token |
| `MOTE_DEMO` | `0` | Set to `1` for demo mode: read-only writes, smaller uploads, locked menu/theme/security settings; see [Demo mode](docs/demo.md) |
| `MOTE_THEMES_DIR` | see below | Theme directory; prefers `themes/` next to the binary, then falls back to the data directory when unwritable |
| `MOTE_TRUSTED_PROXIES` | empty | Trusted proxy IPs / CIDRs (comma- or space-separated); only these peers may supply `X-Forwarded-For` / `X-Real-IP`, and forwarding headers are ignored by default |
| `TZ` | system timezone | Site timezone for publishing and moment dates |

The `-data-dir` and `-listen` flags are also available. `data/config.json` can be edited directly; writes use a temporary file plus rename and mode `0600`.

## Setup flow

| Step | Content |
| --- | --- |
| 1. Site | Site name, logo and interface language; the site URL defaults to the current origin. The language is detected from the browser and server environment automatically |
| 2. Database | SQLite (default) or MySQL, with a connection test |
| 3. Admin | Admin username and bcrypt password; the wizard creates and signs in the admin, then moves to the theme step |
| 4. Theme | Automatically complete and skipped when a usable theme already exists (for example pre-seeded by Docker, the installer or a complete bundle); otherwise install the official Mote Folio theme in one click or upload a local `.zip` theme package (30 MB limit, works offline). You may also explicitly skip this step |

The setup entry is fixed at `/setup` and does not follow `MOTE_ADMIN_PATH`; the wizard finalizes initialization only when `POST /api/setup/complete` succeeds after the administrator exists, after which `/setup` returns 404 (legacy clients that omit `defer_completion` when calling `/api/setup/admin` still complete immediately for compatibility). Refreshing `/setup` resumes at the theme step; if the login session was lost, sign in with the administrator account created in step 3 and return to `/setup` to continue. After the administrator exists, the theme-install and setup-completion endpoints require an administrator session (browser cookie) and same-origin/CSRF validation. The login page no longer links to setup. Set `MOTE_SETUP_TOKEN` to require an extra token.

Installing or uploading a theme in the wizard activates it and redirects to the public home page `/`. Choosing “Skip for now” explicitly warns that public pages return 503 until a theme is installed, finalizes setup, and redirects to the admin themes page (default `/admin/#/themes`) so you can continue with the one-click official install or a zip upload.

The default console entry is `/admin/`. Enable two-factor authentication or add a passkey in **Settings → Security** after setup.

## Admin entry

Change the console path in **Admin → Settings → Security → Admin entry**:

1. Click **Change entry**.
2. Enter a new path such as `/control-panel`.
3. Enter the current password and, if enabled, a TOTP code or recovery code.
4. Save. The old entry stops working immediately; reopen the console at the new entry.

Rules:

- Letters, digits, dots, underscores, tildes and hyphens are allowed; multiple path segments are supported; the limit is 128 characters.
- Empty/root paths, query strings, fragments, schemes/domains, backslashes, `..`, encoded separators, control characters and non-ASCII characters are rejected.
- Reserved routes and their subpaths are rejected, including `/api`, `/post`, `/posts`, `/login`, `/settings`, `/assets`, `/uploads` and `/sitemap.xml`.
- Retired paths are rejected by the backend before the mux: **HTTP 401**, no 301/302, no admin HTML, no API payload and no hint of the new entry.
- The new entry survives restarts. Old entries are stored in `retired_admin_paths` in `data/config.json`.
- Admin APIs remain at `/api/admin/*` and keep their own session, CSRF, authorization and rate-limit checks.
- `MOTE_ADMIN_PATH` takes precedence and locks the UI; remove it before changing the entry in the browser.

## Modules and themes

### Modules

Built-in modules are enabled by default and can be toggled in **Admin → System → Modules** at any time:

| Module ID | Function | Behavior when disabled |
| --- | --- | --- |
| `links` | Link directory and applications | Hides public and admin entries; pages and APIs return 404 |
| `probe` | Probe data and the server-status section of the public detection page | Hides probe data and its page section; probe APIs return 404 |
| `monitor` | HTTP site monitoring | Hides the monitoring section, stops the scheduler and cancels in-flight checks; monitoring APIs return 404. The detection page stays available while probe is enabled |
| `stats` | Analytics dashboards | Hides analytics entries; stats and Umami proxy APIs return 404 |

Module state lives in the database, not the config file. Disabling a module never deletes existing data; re-enabling it restores access.

### Theme directory and rules

The Mote backend no longer embeds a public frontend; every theme is a standalone directory. The official default theme **Mote Folio** is maintained and released in its own repository, [usxs/mote-theme-folio](https://github.com/usxs/mote-theme-folio). Each release or Docker image build resolves the latest stable theme once and pins every artifact from that run (the `ThemeVersion` injected into bare binaries, complete bundles, `folio.zip`, the install script and the Docker seed) to the same theme version, letting backend and theme upgrade independently. Themes are discovered in this order:

1. the directory set by `MOTE_THEMES_DIR`;
2. `themes/` next to the binary (when present or creatable);
3. `themes/` inside the data directory (fallback when Docker or the binary directory is read-only).

On startup, before the setup wizard, Mote seeds themes from `MOTE_THEMES_SEED_DIR` (multiple paths separated by `os.PathListSeparator`; overrides the defaults), then `themes-seed/` next to the binary, then `themes/` next to the binary (only when it is not the resolved theme directory). Each source directory should contain one or more theme directories such as `folio/`. Only valid themes are copied, existing themes are never overwritten, and missing or unwritable sources are logged without blocking startup.

Each theme uses one directory, whose name is the theme ID:

```text
themes/
└── paper/
    ├── theme.json
    ├── index.html
    ├── hero.html        # optional: home hero template
    ├── error.html       # optional: standalone error page
    ├── preview.png
    └── assets/
        ├── theme.js
        └── style.css
```

Example `theme.json`:

```json
{
  "id": "paper",
  "name": "Paper",
  "version": "1.0.0",
  "author": "your-name",
  "description": "A minimal paper-textured theme",
  "preview": "preview.png",
  "repository": "usxs/mote-theme-folio",
  "release_asset": "folio.zip"
}
```

Rules:

- `id` must match the directory name and contain only lowercase letters, digits, dots, underscores and hyphens.
- The root must contain `theme.json` and `index.html`; an empty `name` falls back to the ID, and an empty `version` is treated as `1.0.0`.
- The public site is a server-rendered MPA: a theme is an HTML/CSS/JS shell, and Mote injects the full page HTML into `<main id="main">`.
- `index.html` must contain `<main id="main">` and `<!--seo:start-->...<!--seo:end-->`; the title, description, canonical, OG tags and body are all generated on the server.
- Theme JS should only add enhancements such as theme switching, menus, comments and lightboxes; do not fetch page data, replace `#main`, or set title/meta with JS.
- An optional `error.html` handles 401/404/500/503 and other errors; Mote returns the real status code and `X-Robots-Tag: noindex`.
- An optional `hero` declaration references a home hero template and boolean setting; the backend renders it using generic placeholders and omits it when undeclared or disabled.
- `/assets/config.js` is generated by the backend for the current site; themes can load it to read the site name, version and timeout settings.
- Theme assets use `no-cache`; refresh after switching themes or updating files.
- The active theme resolves from `active_theme`; when it is empty, missing or broken, Mote falls back to `folio` when installed, otherwise to the first usable theme sorted by ID, without rewriting the stored choice. When no usable theme exists, public pages return 503 with a hint to install or enable a theme, while the admin stays usable.

Full theme development guide (directory layout, `theme.json`, settings schema, hero, SSR/SEO injection, error-page contract and public API): [docs/theme-development.md](docs/theme-development.md).

**Admin → System → Themes** lists and activates themes, installs or updates `.zip` packages and deletes non-active themes. When no usable theme exists, the page shows a prominent “Install official theme Mote Folio” button that downloads from the fixed official source and activates it automatically. Public pages return 503 with localized instructions to open **Admin → System → Themes** and install the official theme or upload a package, without exposing a custom admin path. A package may be the theme root or a wrapper directory containing one theme; a package with an existing ID atomically replaces that theme (including the active one) while preserving `theme.<id>.*` settings. Installation rejects Zip Slip path traversal, absolute paths, symlinks, too many files and oversized archives. Default limits: 30 MB archive, 10 MB per file, 80 MB extracted, 1000 files. Themes that declare `repository` (GitHub `owner/repo`) are checked for new stable Releases when you open Themes (cached 6 hours; failures 10 minutes; no release 1 hour). A newer version is highlighted only on that theme's card, and the admin confirms the one-click update, which downloads the latest Release asset named by `release_asset` (default `<id>.zip`) and keeps settings; “Check for updates” forces a refresh. Without a repository or when a check fails, upload a zip manually. The active theme cannot be deleted directly (switch to another theme first), so at least one enabled theme is always kept.

### Theme settings

A theme can declare its own settings form under `settings` in `theme.json`. **System → Themes** renders it for the active theme, so no theme-specific admin code is required:

```json
{
  "id": "paper",
  "name": "Paper",
  "version": "1.0.0",
  "settings": [
    {
      "key": "home",
      "label": "Home",
      "description": "Hero and post list on the home page.",
      "fields": [
        {
          "key": "hero_title",
          "label": "Hero title",
          "type": "text",
          "default": "",
          "max_length": 60,
          "placeholder": "Falls back to the site name"
        },
        {
          "key": "posts_per_page",
          "label": "Posts per page",
          "type": "number",
          "default": 10,
          "min": 1,
          "max": 50,
          "integer": true,
          "unit": "posts"
        },
        {
          "key": "accent_color",
          "label": "Accent color",
          "type": "color",
          "default": "#2f6f5e"
        }
      ]
    }
  ]
}
```

Supported field types:

| Type | Notes |
| --- | --- |
| `text` / `textarea` | Single-line / multi-line text with `max_length`, `placeholder`, `help`; textarea defaults to 5000 characters |
| `number` | Number with optional `min`, `max`, `integer` and `unit` |
| `boolean` | Toggle |
| `select` | Dropdown using `options: [{"value":"...","label":"..."}]` |
| `url` | `http(s)` URL or site-relative `/` path |
| `color` | `#RGB` or `#RRGGBB` hex color |

- A theme may declare up to 20 groups and 160 fields. Field keys use lowercase letters, digits and underscores and must start with a letter; group and field labels are shown in the admin.
- Theme setting values are stored as `theme.<theme-id>.<field-key>` in the settings table and validated against the schema. Values that become invalid after a theme update fall back to the field default.
- `GET /api/v1/theme` returns the active theme and its groups with values, so the theme frontend can load them at boot.
- `GET/PUT /api/admin/theme-settings` reads and writes the form. The PUT body is `{"theme_id":"...","values":{...}}` and only accepts the active theme; a stale theme ID returns 409. When no theme is usable it returns `404 theme_not_found`.
- Site-level settings are not owned by themes: posts per page, default cover, footer copyright and registration details live under **Settings → System settings** in `site.*`. The official theme's hero toggle is stored as `theme.folio.hero_enabled`; legacy sites without that value fall back to `site.hero_enabled`.

## Notification templates and bilingual UI

### Notification templates

**Settings → Notifications → Notification templates** manages these scenes:

| Scene | Recipient | Trigger |
| --- | --- | --- |
| `link_approved` | Link owner | An admin sets a link to **Approved** and the link has an email address |
| `link_rejected` | Link owner | An admin sets a link to **Rejected**, with an optional rejection reason |
| `comment_new` | Site owner email | A new comment arrives |
| `comment_approved` | Comment author | A comment is approved |
| `comment_reply` | Replied-to author | A reply is posted |

Each scene stores its email subject, HTML body and Bark title/body/group/icon/sound separately. The editor supports placeholders such as `{{site_name}}`, `{{link_name}}`, `{{link_url}}`, `{{reason}}`, `{{comment_content}}` and `{{post_title}}`, renders a live email and Bark preview with sample data on the right, and lists the variables available for that scene. Templates are stored in the database; defaults are seeded on first startup and can be restored at any time. Every real email and Bark push reads the current template.

Default emails use table/container layouts, inline CSS, the site logo/name, a clear status label, an information card and footer links. They are designed to hold up in Gmail, Apple Mail, QQ Mail and Outlook. SMTP and Bark delivery run asynchronously after the admin action; failures are logged without blocking the review API.

### Interface language

- **Settings → General → Preferred language** offers Simplified Chinese and English. Saving applies immediately without a refresh or restart.
- The public site and admin share the site language. Switching updates `<html lang>`, navigation, buttons, hints, the notification template editor and the version panel.
- The English language pack is embedded in the backend binary and served from `/api/v1/i18n/en` with long-lived caching. User content such as posts, pages, comments and links is never machine-translated.
- The setup wizard detects the language automatically: browser `Accept-Language` first, then server `LANG`, `LC_ALL` or `LC_MESSAGES`. Chinese environments default to Chinese and everything else defaults to English; the wizard header still offers a manual switch.

## Versions and updates

- **Current stable release**: [Releases](https://github.com/usxs/mote/releases)
- **Changelog**: [CHANGELOG](CHANGELOG.md)

The admin **Version & updates** panel shows:

- the running version and its channel (release / prerelease / development);
- the latest formal GitHub Release version and publication time;
- release notes rendered from Markdown (raw HTML is escaped and dangerous links are removed) plus a GitHub link when an update exists;
- a manual **Check for updates** button;
- explicit failure, no-release and ahead states.

Comparison uses the semantic-version core. A development build such as `0.4.6-29-gf9b962b` is not treated as older than `0.4.6`. GitHub API failures, timeouts, rate limits, draft/prerelease releases and invalid tags never produce a false update notice.

The check is read-only. It never downloads, overwrites configuration or changes data. Before upgrading, back up the data directory (`MOTE_DATA_DIR`) and the theme directory (`MOTE_THEMES_DIR` or `themes/` next to the binary); replace the binary/image and the database migrates automatically to v17 on startup.

## Data and backups

Default layout:

```text
data/
├── config.json     # setup state, database config, active/retired admin entries
├── mote.db         # SQLite (absent in MySQL mode)
├── uploads/        # media files (all groups share the flat directory), served at /media/<filename>
└── themes/         # fallback when MOTE_THEMES_DIR or binary themes/ is not used
```

Themes are not necessarily inside the data directory. If you use `MOTE_THEMES_DIR` or `themes/` next to the binary, include that directory in backups. Module switches, the active theme and theme settings live in the database.

**Admin → System → Backup & restore** downloads a complete backup (`manifest.json`, a snapshot of the current database and `uploads/`), or uploads a backup package. An uploaded package is staged and applied on the next service start, before the database opens.

A restore package does not include `config.json`, theme directories or the binary, so it does not overwrite the listen address, database connection or admin entry; the database driver must match the current instance. Data from before the restore is kept in a `.pre-restore-*` folder in the data directory.

The **Automatic backup** card on the same page creates the same local backups on a schedule and can optionally upload them to WebDAV or S3-compatible storage:

- **Schedule**: interval hours (1–168), daily, or weekly, using the site timezone. You can also save the settings and click **Back up now**.
- **Retention**: keep the latest 7 copies by default, configurable from 0 to 100. When exceeded, old local and remote backups are pruned; 0 disables automatic cleanup.
- **Remote storage**: WebDAV (remote directory defaults to `/mote-backups`) or S3-compatible storage (prefix defaults to `mote-backups/`), with connection testing and automatic upload after saving. Leave passwords/keys blank when editing to keep the stored values; they are never shown in the page.
- **Failure notifications**: optionally send a failure notification through enabled email / Bark when a backup or upload ultimately fails; secrets are excluded from notifications.
- **Local backup list**: view, download or delete local backup files. Remote backups are not listed here; download the archive from remote storage and restore it through **Backup & restore**. Remote archives are not encrypted, so use HTTPS and trust the storage service.

To back up manually:

1. Stop Mote, or use `sqlite3 mote.db ".backup 'mote-backup.db'"` for a consistent SQLite copy.
2. Copy the whole `data/` directory, including `config.json`, the database, uploads and any `themes/` directory.
3. Copy `MOTE_THEMES_DIR` or the `themes/` directory next to the binary when used.
4. Docker users should back up the `mote-data` volume and any separately mounted theme directory.

To restore, stop the service, put the backup back at `MOTE_DATA_DIR`, and start Mote. The schema migrates automatically to v17 on startup; back up both the data directory and the theme directory before upgrading.

## Deployment

### Cloudflare Tunnel, single origin

1. Run Mote on a small host at `127.0.0.1:8787`.
2. Expose `8787` as your domain through Cloudflare Tunnel.
3. Open the site and finish setup. Pages, admin, API, media and RSS all come from the same Go process; no Pages project or CORS setup is needed.

### Nginx reverse proxy

Proxy `/` to Mote, preserve `Host`, `X-Forwarded-For` and `X-Forwarded-Proto`, and add the Nginx address to `MOTE_TRUSTED_PROXIES` (for example `127.0.0.1/32`). See [deployment](docs/deployment.md).

## Release process (maintainers)

Formal releases are driven only by Git tags; ordinary commits do not create a release.

1. Update both `CHANGELOG.md` and `CHANGELOG.en.md`; each must contain the matching `## [x.y.z]` section. The release workflow fails when either language is missing.
2. Run `go test ./...` and `go vet ./...`.
3. Create and push the tag:

   ```bash
   git tag -a vX.Y.Z -m "Mote vX.Y.Z"
   git push origin vX.Y.Z
   ```

4. The `release` GitHub Actions workflow will:
   - reject tags that are not `vMAJOR.MINOR.PATCH`;
   - require matching Chinese and English CHANGELOG sections;
   - run `go vet` and the full test suite;
   - resolve and verify the latest stable official theme once (tag and sha256) and use that version throughout this release;
   - build Linux/macOS/Windows bare binaries (with `ThemeVersion` injected) and five complete platform bundles named `mote-<version>-<os>-<arch>-bundle.tar.gz` (`.zip` on Windows), each containing the binary, `themes/folio/` and `README.txt`;
   - upload the five standalone binaries, five complete bundles and the verified `folio.zip` as Release assets;
   - build and push `ghcr.io/usxs/mote` images for `linux/amd64` and `linux/arm64`, with the same pinned official theme seeded in the image;
   - create a GitHub Release with bilingual notes generated from both changelogs; the notes include the matching `docker pull` command and record the official theme version. The `docker-publish` workflow still handles `main` builds and manual runs, resolving its own theme once per run.

If tests, builds or notes are missing, no release is published. Confirm the tag points to the intended `main` commit first.

## Development

```bash
go test ./...       # unit and end-to-end tests (including internal/arch layering tests)
go test -race ./... # race detector
go vet ./...
make build          # ./bin/mote
make docker         # build the image
```

The frontend and admin have no Node build step. The admin lives in `internal/adminui/static/`; rebuild the binary after changing it. Site appearance comes from the standalone theme repository or themes in `themes/`; use `scripts/fetch-theme.sh` to fetch the official theme locally and hot-switch it in the admin without rebuilding the backend. Run `go test ./...` and `go test -race ./...` after Go changes, and `node --check` for native JS changes.

## Repository layout

```text
cmd/mote/               sole composition root: entrypoint, flags and wiring
internal/config/        config, setup state, admin-entry validation
internal/store/         SQLite/MySQL data layer, migrations, CRUD
internal/server/        HTTP composition root: routing, middleware, setup, public/admin APIs
internal/server/*/      domain subpackages: httpx, sitecfg, redirects, probe, webhooks, monitor, media, modules, notifications, links, captcha, comments, indexnow, authn, newsletter, analytics, feed, favicon, themes, portability
internal/lifecycle/     background worker lifecycle management (independent start/stop, graceful exit)
internal/model/         presentation-only models
internal/backup/        backup package format and restore
internal/autobackup/    automatic backup scheduler
internal/safehttp/      outbound HTTP SSRF protection
internal/theme/         theme discovery, Zip install/update validation and safe paths
internal/notify/        SMTP, Bark and notification template rendering
internal/i18n/          embedded English language pack and language detection
internal/adminui/       embedded build-free admin console
internal/markdown/      Markdown renderer
internal/update/        GitHub Release checker
internal/arch/          executable architecture layering tests
themes/                 theme directory (read at runtime, not compiled; seeded by scripts/image)
api/openapi.yaml        OpenAPI 3.1 contract
docs/                   documentation and demo screenshots
scripts/                deployment, publish and release-notes tools
```

## API and AI

- `GET /api/v1/openapi.yaml` — the full API contract.
- `GET /api/v1/ai-prompt` / `.md` — a ready-to-paste prompt for AI-assisted frontend work, including page and API conventions.
- Admin APIs live under `/api/admin/*`; authentication under `/api/auth/*`; responses use a consistent `{ok,data,meta}` envelope with stable error codes.
- Public pages are server-rendered; the API mainly serves comments, search suggestions and external clients, and does not supply above-the-fold content.
- Themes are no longer embedded in the binary. The official theme is maintained separately at [usxs/mote-theme-folio](https://github.com/usxs/mote-theme-folio); you can also place or upload custom themes in `themes/` and hot-switch or update them without rebuilding the backend.

## Contributing and support

- Issues: <https://github.com/usxs/mote/issues>
- Before a pull request, run `go vet ./...` and `go test ./...`, and keep changes focused.
- For security issues, do not post exploitable details publicly; report them privately via GitHub following [SECURITY.md](SECURITY.md).

## License

[MITNC-1.0](LICENSE) © 2026 usxs
