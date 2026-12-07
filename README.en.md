# Mote

> A lightweight self-hosted home for a blog, moments and bookmarks.

Mote is a **single-binary, build-free** content system. The backend is written in Go, uses SQLite by default (MySQL optional), and renders Markdown on the server. The admin console and the public frontend are plain HTML/CSS/JS, embedded in and served by the same process on the same origin.

It is for people who want to keep writing for years without maintaining a frontend toolchain: download one file or start one container, finish the web wizard, and start publishing.

[中文 README](README.md) · [Documentation](docs/) · [API contract](api/openapi.yaml) · [Releases](https://github.com/usxs/mote/releases)

---

## Highlights

### Writing and content

- Manage **posts, pages, moments, categories, tags, media, comments and navigation** in the browser.
- Markdown editor with **write / preview / compare** views, a formatting toolbar, shortcuts, and drag/paste image uploads.
- Drafts, pinned posts, hidden posts, scheduled publication, excerpts, covers, tags and whole-post encryption.
- Uploaded images produce 320 / 640 / 1280 / 2560 px WebP variants; originals are not kept long-term.
- Comment moderation, replies, IP blocking, and SMTP / Bark notifications.
- SQLite FTS5 + trigram indexing for CJK substring search; short queries and MySQL fall back to `LIKE`.

### Reading experience

- **One-time home Hero**: shown on the first visit only. Refreshes, returning from a post, the logo, the Home link, new tabs and browser restarts do not replay it. The flag lives in localStorage and a pre-paint guard prevents the server-rendered list from flashing.
- Responsive home, post detail, category/tag, archive, search, moments timeline, standalone pages and bookmark navigation.
- Per-page title, description, canonical, Open Graph, Twitter Card and Article/Breadcrumb JSON-LD.
- Paged sitemap, RSS and robots.txt; search-engine verification and indexing controls in the admin.
- `prefers-reduced-motion` is respected; the Hero falls back to a static presentation.

### Security and operations

- Single-origin deployment: pages, admin, API, media and RSS need no CORS or second domain.
- bcrypt passwords, CSRF checks, login rate limits, session management, TOTP two-factor authentication, recovery codes and WebAuthn passkeys.
- Scoped read-only / read-write API keys for scripts and external tools.
- **Custom admin entry**: the default is `/admin`; change it in **Settings → Security → Admin entry**. The change requires the current password and, when enabled, a TOTP or recovery code. The old path immediately returns HTTP 401 with no redirect and no hint about the new address.
- Update checks only use formal GitHub **Releases**; release, prerelease and development builds are distinguished, and git commits or development builds are never mistaken for a newer version.

## Screenshots

> These screenshots come from an isolated local demo site, **Mote Demo**, with fictional posts, categories, accounts and a local data directory. They contain no production data, domains, accounts or secrets. The demo runs the same UI as this repository.

![One-time home Hero](docs/screenshots/home-hero.png)

| Normal home | Post detail |
| --- | --- |
| ![Post list](docs/screenshots/home.png) | ![Post detail](docs/screenshots/post.png) |

| Admin dashboard | Post editor |
| --- | --- |
| ![Admin dashboard](docs/screenshots/admin-dashboard.png) | ![Post editor](docs/screenshots/admin-editor.png) |

| System settings and version panel | Security settings and admin entry |
| --- | --- |
| ![System settings](docs/screenshots/admin-settings.png) | ![Security settings](docs/screenshots/admin-security.png) |

| Mobile Hero | Mobile home | Mobile post |
| --- | --- | --- |
| ![Mobile Hero](docs/screenshots/mobile-home-hero.png) | ![Mobile home](docs/screenshots/mobile-home.png) | ![Mobile post](docs/screenshots/mobile-post.png) |

## Stack

| Layer | Implementation |
| --- | --- |
| Backend | Go 1.27+, standard `net/http`, one binary |
| Database | SQLite (`modernc.org/sqlite`, default, CGO-free) or MySQL |
| Frontend | Plain HTML / CSS / JavaScript; no framework, build step or CDN |
| Admin | Embedded static SPA, packaged with `go:embed` |
| Markdown | `goldmark` |
| Media | `golang.org/x/image` + `gen2brain/vpx` for WebP variants |
| Auth | bcrypt, TOTP, WebAuthn, HttpOnly sessions, CSRF, API keys |
| Search | SQLite FTS5 + trigram, with `LIKE` fallback |
| Releases | GitHub Actions multi-platform builds, GitHub Releases, GHCR image |

## Quick start

### Docker (recommended)

```bash
docker run -d --name mote \
  -p 8787:8787 \
  -v mote-data:/data \
  -e TZ=Asia/Shanghai \
  ghcr.io/usxs/mote:latest
```

Open <http://localhost:8787/>. The first visit goes to the setup wizard.

Or use Compose:

```bash
docker compose up -d
```

### Binary

Download a build from [Releases](https://github.com/usxs/mote/releases):

```bash
chmod +x mote-linux-amd64
MOTE_DATA_DIR=./data ./mote-linux-amd64
```

Windows users run the matching `.exe`. The default listen address is `:8787`.

### From source

```bash
CGO_ENABLED=0 go build -trimpath -o mote ./cmd/mote
MOTE_DATA_DIR=./data ./mote
```

Or:

```bash
make build        # ./bin/mote, version from git describe
make run          # development run with ./data
```

Go 1.27+ is required. The frontend and admin are plain static assets; Node.js, npm and bundlers are not needed.

## Configuration

| Variable | Default | Purpose |
| --- | --- | --- |
| `MOTE_DATA_DIR` | `./data` | Config, SQLite database and uploads |
| `MOTE_LISTEN` | `:8787` | HTTP listen address |
| `MOTE_ADMIN_PATH` | `/admin` | Admin entry; when set, the UI cannot change it |
| `MOTE_DB_DRIVER` | `sqlite` | `sqlite` or `mysql` |
| `MOTE_DB_DSN` | empty | MySQL DSN |
| `MOTE_UPDATE_TOKEN` | empty | Optional GitHub token for a higher API limit |
| `MOTE_SETUP_TOKEN` | empty | Optional setup-wizard access token |
| `TZ` | system timezone | Site timezone for publishing and moment dates |

The `-data-dir` and `-listen` flags are also available. `data/config.json` can be edited directly; writes use a temporary file plus rename and mode `0600`.

## Setup flow

| Step | Content |
| --- | --- |
| 1. Site | Site name and logo; the site URL defaults to the current origin |
| 2. Database | SQLite (default) or MySQL, with a connection test |
| 3. Admin | Admin username and bcrypt password; the console opens immediately |

The wizard locks itself after initialization. Set `MOTE_SETUP_TOKEN` to require an extra token. The default console entry is `/admin/`; enable two-factor authentication or add a passkey in **Settings → Security** after setup.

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

## Versions and updates

- **Current stable release**: [v0.4.10](https://github.com/usxs/mote/releases/tag/v0.4.10) (2026-12-07).
- **Release notes**: see the `0.4.10` section of [CHANGELOG](CHANGELOG.md).
- **Releases**: <https://github.com/usxs/mote/releases>
- **Changelog**: [CHANGELOG.md](CHANGELOG.md)

The admin **Version & updates** panel shows the running version and channel (release / prerelease / development), the latest formal GitHub Release and publication time, release notes and a GitHub link when an update exists, plus a manual check button and explicit failure/no-release/ahead states.

Comparison uses the semantic-version core. A development build such as `0.4.6-29-gf9b962b` is no longer treated as older than `0.4.6`. GitHub API failures, timeouts, rate limits, draft/prerelease releases and invalid tags set an error or informational state with `has_update = false`; they never produce a false update notice.

The check is read-only. It never downloads, overwrites configuration or changes data. Upgrade by replacing the binary/image and keeping the whole data directory.

## Data and backups

```text
data/
├── config.json     # setup state, database config, active/retired admin entries
├── mote.db         # SQLite (absent in MySQL mode)
└── uploads/        # media files, served at /media/
```

To back up:

1. Stop Mote, or use `sqlite3 mote.db ".backup 'mote-backup.db'"` for a consistent SQLite copy.
2. Copy the whole `data/` directory, including `config.json`, the database and uploads.
3. Docker users can back up the `mote-data` volume.

To restore, stop the service, put the backup back at `MOTE_DATA_DIR`, and start Mote. Schema migrations run automatically; a full backup before upgrading is still recommended.

## Deployment

### Cloudflare Tunnel, single origin

1. Run Mote on a small host at `127.0.0.1:8787`.
2. Expose `8787` as your domain through Cloudflare Tunnel.
3. Open the site and finish setup. Pages, admin, API, media and RSS all come from the same Go process; no Pages project or CORS setup is needed.

### Nginx reverse proxy

Proxy `/` to Mote and preserve `Host`, `X-Forwarded-For` and `X-Forwarded-Proto`. See [deployment](docs/deployment.md).

## Release process (maintainers)

Formal releases are driven only by Git tags; ordinary commits do not create a release.

1. Update `CHANGELOG.md`; ensure a `## [x.y.z]` section exists.
2. Run `go test ./...` and `go vet ./...`.
3. Create and push the tag:

   ```bash
   git tag -a v0.4.10 -m "Mote v0.4.10"
   git push origin v0.4.10
   ```

4. The `release` GitHub Actions workflow will:
   - reject tags that are not `vMAJOR.MINOR.PATCH`;
   - require the matching CHANGELOG section;
   - run `go vet` and the full test suite;
   - build Linux/macOS/Windows binaries;
   - create the GitHub Release using the CHANGELOG body;
   - build and push the `ghcr.io/usxs/mote` image.

If tests, builds or notes are missing, no release is published. Confirm the tag points to the intended `main` commit first.

## Development

```bash
go test ./...       # unit and end-to-end tests
go vet ./...
make build          # ./bin/mote
make docker         # build the image
```

The frontend and admin have no Node build step. Edit `frontend/` or `internal/adminui/static/` and rebuild the binary.

## Repository layout

```text
cmd/mote/               entrypoint and flags
internal/config/        config, setup state, admin-entry validation
internal/store/         SQLite/MySQL data layer, migrations, CRUD
internal/server/        HTTP API, sessions, uploads, RSS, setup, routing
internal/notify/        SMTP and Bark notifications
internal/adminui/       embedded build-free admin console
internal/markdown/      Markdown renderer
internal/update/        GitHub Release checker
frontend/               official public frontend (embedded by the backend)
api/openapi.yaml        OpenAPI 3.1 contract
docs/                   documentation and demo screenshots
scripts/                deploy, publish, snapshot and release-notes tools
```

## API and AI

- `GET /api/v1/openapi.yaml` — the full contract.
- `GET /api/v1/ai-prompt` / `.md` — a ready-to-paste prompt for generating a frontend against the same API.
- Admin APIs live under `/api/admin/*`; authentication under `/api/auth/*`; responses use a consistent `{ok,data,meta}` envelope with stable error codes.
- Keep the official frontend or replace `frontend/` and rebuild; the backend contract does not need to change.

## Contributing and support

- Issues: <https://github.com/usxs/mote/issues>
- Before a pull request, run `go vet ./...` and `go test ./...`, and keep changes focused.
- For security issues, do not post exploitable details publicly; contact the maintainer privately first.

## License

[MIT](LICENSE) © 2026 usxs
