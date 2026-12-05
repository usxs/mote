# Mote

> A lightweight self-hosted home for a blog, moments and bookmarks.

Mote is a **single-binary, zero-runtime** content system. The backend is written in Go, ships with SQLite by default (MySQL optional), renders Markdown on the server, and includes an admin console plus a first-run setup wizard. The frontend is a build-free static template that can be served by the backend or deployed to Cloudflare Pages.

Mote is designed to be readable by **both humans and AI**: an open `/api/v1`, an OpenAPI description and an AI-oriented frontend prompt are part of the repository.

[中文 README](README.md) · [Documentation](docs/) · [API contract](api/openapi.yaml)

---

## Highlights

- **Two deployment shapes**: one binary or the official Docker image; frontend same-origin or fully separated.
- **First visit is the wizard**: site info → database (SQLite/MySQL) → admin account → frontend bundle, all in the browser.
- **Write everything in the browser**: posts, pages, moments, categories, tags, media, comment moderation and navigation.
- **Lightweight full-text search**: SQLite FTS5 with trigram indexing for CJK substring queries; short queries and MySQL fall back to `LIKE`, with no external search service.
- **Comment notifications**: new comments reach the owner by SMTP email and Bark; authors get an email when a comment is approved or replied to.
- **Search-friendly by default**: per-page title / description / canonical, Open Graph, Twitter Cards and Article/Breadcrumb JSON-LD; generated paged sitemaps and robots.txt, with Google / Bing verification and an indexing switch in the admin.
- **Comfortable editing**: posts and moments accept click, drag and paste image uploads with automatic Markdown or image-list insertion; admin buttons share consistent loading / success / error states, and the success check never keeps spinning.
- **Hero and timeline**: a direct visit or refresh of `/` shows the hero, while in-site “Home” or the logo opens the post list; moments group same-day entries in the site timezone and show the date only on the day's latest entry.
- **Self-hosted media**: uploaded images become 320 / 640 / 1280 / 2560 px WebP variants and the original is discarded; listings use the smallest thumbnail.
- **Private and encrypted posts**: hide a post from the public site, or protect the whole body with an access password. Passwords are never stored; the server decrypts only for an unlock request.
- **Bookmark navigation**: collapsible groups; three-level icon fallback — custom URL → site `favicon.ico` → name initial.
- **Open API**: public `/api/v1`, admin `/api/admin`, sessions and API keys under `/api/auth`; OpenAPI 3.1 included.
- **AI-ready frontend prompt**: `/api/v1/ai-prompt.md` lets any AI build your own frontend against the same contract.
- **Update notice**: checks Releases of `usxs/mote` and only reminds you when you are actually behind.
- **Light**: CGO disabled, build-free frontend, no framework, no CDN, no external runtime.

## Screenshots

| Home hero | Post list |
| --- | --- |
| ![Home hero](docs/screenshots/home.png) | ![Post list](docs/screenshots/posts.png) |

| Post detail | Moments timeline |
| --- | --- |
| ![Post detail](docs/screenshots/post.png) | ![Moments timeline](docs/screenshots/moments.png) |

| Admin | Post editor |
| --- | --- |
| ![Admin](docs/screenshots/admin.png) | ![Post editor](docs/screenshots/editor.png) |

| SEO settings | Mobile |
| --- | --- |
| ![SEO settings](docs/screenshots/seo.png) | ![Mobile home](docs/screenshots/mobile.png) |

> Screenshots come from a running instance; your first-run data is up to you.

## Quick start

### Docker (recommended)

```bash
docker run -d --name mote \
  -p 8787:8787 \
  -v mote-data:/data \
  -e TZ=Asia/Shanghai \
  ghcr.io/usxs/mote:latest
```

Open `http://localhost:8787/`; the first visit redirects to the setup wizard.

Or with Compose:

```bash
docker compose up -d
```

If the image is not published yet, build it from source:

```bash
docker build -t mote .
docker run -d --name mote -p 8787:8787 -v mote-data:/data mote
```

### Binary

Download a build from [Releases](https://github.com/usxs/mote/releases), or compile it:

```bash
CGO_ENABLED=0 go build -o mote ./cmd/mote
MOTE_DATA_DIR=./data ./mote
```

The default listen address is `:8787`. All runtime state (SQLite database, uploads, config) lives in `MOTE_DATA_DIR`.

## Deploy on Cloudflare (Tunnel + Pages)

1. Run Mote on a small host and expose `8787` as `api.example.com` through **Cloudflare Tunnel**.
2. In the wizard set *Frontend URL* to `https://blog.example.com` and *Backend URL* to `https://api.example.com`.
3. Download `mote-frontend.zip` in the last step and upload it to Cloudflare Pages (or connect a Git repository).
4. The generated `config.js` already contains `apiBase`; CORS is derived from the configured domains.

A classic **Nginx reverse proxy + Cloudflare** setup is supported too. See [deployment](docs/deployment.md).

`make publish` runs the whole release locally: tests, GitHub push, Docker backend update, offline snapshot refresh, and Cloudflare Pages upload. See [automated publishing](docs/publish.md).

## Setup flow

| Step | Content |
| --- | --- |
| 1. Site | Site name, logo, frontend URL, backend URL |
| 2. Database | SQLite (default) or MySQL, with a connection test |
| 3. Admin | Admin account and password (bcrypt) |
| 4. Frontend | Download the Cloudflare Pages bundle, or keep the built-in frontend |

When finished, `/admin/` is your console by default. Set `MOTE_ADMIN_PATH` (or `admin_path` in `data/config.json`) to mount it under a custom prefix such as `/ops-console`; the console is served directly there and the old `/admin` route is not redirected to the new location. The wizard locks itself after initialization; set `MOTE_SETUP_TOKEN` if you want an extra secret while setting up a public host.

## Data and backups

```
data/
├── config.json     # setup state + database configuration
├── mote.db         # SQLite (absent in MySQL mode)
└── uploads/        # media files, served at /media/
```

Back up the whole `data/` directory. SQLite runs in WAL mode, so stop the service or use `sqlite3 .backup` for a consistent copy. Docker users can back up the `mote-data` volume.

## Repository layout

```
cmd/mote/               entrypoint and flags
internal/config/        configuration and setup state
internal/store/         SQLite/MySQL data layer, migrations, CRUD
internal/server/        HTTP API, sessions, uploads, RSS, wizard
internal/notify/        SMTP and Bark notifications
internal/adminui/       embedded build-free admin console
internal/markdown/      Markdown renderer
internal/update/        GitHub release checker
frontend/               official static frontend (build-free, Pages-ready)
api/openapi.yaml        OpenAPI 3.1 contract
docs/                   MkDocs documentation
```

## AI friendly

- `GET /api/v1/openapi.yaml` — the full contract.
- `GET /api/v1/ai-prompt` / `.md` — a ready-to-paste prompt describing every page and endpoint.

Use the official frontend or let an AI generate your own; the backend does not need to change.

## Updates

The backend periodically calls `https://api.github.com/repos/usxs/mote/releases/latest` and shows a banner only when a newer version exists. It never downloads or executes anything. An optional `MOTE_UPDATE_TOKEN` raises the GitHub rate limit.

## Development

```bash
go test ./...      # unit + end-to-end tests
go vet ./...
make build         # ./bin/mote
make docker        # build the image
```

Go 1.27+ is required. Admin UI and frontend are plain HTML/CSS/JS with no build step.

## License

[MIT](LICENSE) © 2026 usxs
