# Xamt

Traditional Mongolian community & realtime chat — servers, channels, bots, and a
vertical-script UI (`mn-Mong`, `vertical-lr`).

**Stack:** Go API / WebSocket · Vue 3 / Vite / Pinia · PostgreSQL · Mgl ID OIDC

## Features

- Servers & channels with invites, roles, and member management
- Realtime chat over WebSocket (`/api/v1/ws`)
- Messages: reactions, pins, bookmarks, polls, search
- Media uploads with signed download URLs
- Bot manager + external Bot API (webhooks / interactive actions)
- Traditional Mongolian upright text UI, themes, i18n (`mn` / `en`)
- Auth via Mgl ID (OIDC) with SPA token bridge

## Layout

| Path | Role |
|------|------|
| `cmd/xamt-server/` | Server entrypoint |
| `cmd/schema-check/` | Schema utility |
| `internal/` | Auth, HTTP API, WebSocket, bots, DB, domain |
| `frontend/` | Vue 3 SPA |
| `run.sh` | Local backend launcher (env defaults + `go run`) |

## Prerequisites

- Go 1.22+ (module uses newer toolchain; install a current Go)
- Node.js 20+ (frontend)
- PostgreSQL with a database (default name: `xamt_dev`)

## Setup

### Backend

```bash
# optional: copy secrets into .env at the repo root (gitignored)
./run.sh
```

Default HTTP port: **4002**. Health check: `GET /healthz`.

`run.sh` loads `.env` from the repo root (or a local override), sets development
defaults, then runs:

```bash
go run ./cmd/xamt-server
```

### Frontend

```bash
cd frontend
npm install
npm run dev
```

Dev UI: [http://localhost:5173](http://localhost:5173).

Vite proxies `/api` and `/uploads` to the backend (see `frontend/vite.config.ts`).
Adjust the proxy target if your API host differs from the default Tailscale /
LAN address.

### Production-ish frontend build

```bash
cd frontend
npm run build
npm run preview
```

## Environment

Set via repo-root `.env` (preferred) or the process environment.
`run.sh` supplies local defaults for most values.

| Variable | Notes |
|----------|--------|
| `PORT` | HTTP port (default `4002`) |
| `DATABASE_URL` | Postgres URL (**required** by the server) |
| `SECRET_KEY_BASE` | Session / signing secret |
| `STORAGE_DIR` | Upload storage directory |
| `ALLOW_PRIVATE_WEBHOOKS` | Allow private/LAN bot webhook targets (`true`/`false`) |
| `MGL_ID_ISSUER` | Mgl ID OIDC issuer |
| `MGL_ID_CLIENT_ID` / `MGL_ID_CLIENT_SECRET` | OIDC client credentials |
| `MGL_ID_REDIRECT_URI` | Browser OIDC callback on the API (`/auth/mgl/callback`) |
| `MGL_ID_CLIENT_REDIRECT_URIS` | CSV allow-list of SPA / native redirect URIs |
| `WS_ALLOWED_ORIGINS` | CSV WebSocket allowed origins |

Optional Postgres helpers used only by `run.sh` when building `DATABASE_URL`:
`PGUSER`, `PGPASSWORD`.

## API surface (high level)

| Area | Examples |
|------|----------|
| Auth | `POST /api/v1/auth/mgl/url`, `POST /api/v1/auth/mgl/callback`, `GET /auth/mgl/callback` |
| Realtime | `GET /api/v1/ws` |
| Chat | servers, channels, messages, uploads |
| Discovery | search, bookmarks, pinned |
| Bots | manager under `/api/v1/servers/{id}/bots`, Bot API under `/api/v1/bot/...` |
| Admin | `/api/v1/admin/users` |

## Frontend scripts

| Command | Purpose |
|---------|---------|
| `npm run dev` | Vite dev server |
| `npm run build` | i18n sync + typecheck + production build |
| `npm run preview` | Preview production build |
| `npm run test:e2e` | Playwright e2e |
| `npm run i18n:sync` | Sync gettext / locale JSON |

## Notes

- Do not commit `.env` — it is gitignored.
- Upload files land under `STORAGE_DIR` (local default often `priv/uploads`).
- For mainland Go module fetch, `run.sh` may set `GOPROXY=https://goproxy.cn,direct`.
