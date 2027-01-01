# Xamt

A minimal Discord-style community app for traditional Mongolian script. Channel messages live in **mgl-messaging**, identity comes from **mgl-id** OAuth2/OIDC, and ecosystem events are forwarded into channels through declarative `event_routes` and `channel_integrations`.

Each Xamt channel maps 1:1 to an mgl-messaging conversation.

## Architecture

| Responsibility | Service |
| --- | --- |
| Login / tokens | mgl-id (OAuth2 Authorization Code + PKCE, BFF cookie session) |
| Channel messages / WebSocket | mgl-messaging (frontend MessagingClient) |
| Attachment uploads | mgl-storage (browser direct upload) |
| Push / in-app notifications | mgl-notification |
| Servers, channels, invites, reactions, event bindings | this repo (Xamt BFF) |
| Identity sync and notice routing | mgl-event-bus |

The BFF stores encrypted mgl-id tokens in a cookie-backed session, then hands an access token to the browser so MessagingClient can talk to mgl-messaging directly.

## Layout

```
cmd/server/                 BFF entrypoint
internal/auth/              OAuth2 session and token verification
internal/httpapi/           HTTP API
internal/server/            Servers, members, invites
internal/channel/           Channels, integrations, reactions
internal/events/            Event-bus identity sync and notice routing
internal/messagingclient/   Service-to-service mgl-messaging client
internal/notify/            mgl-notification client
migrations/                 PostgreSQL schema
configs/                    Declarative event route files
xamt-web/                   Vue 3 frontend
```

## Prerequisites

- Go 1.24+
- Node.js 20+
- PostgreSQL
- Running sibling services: mgl-id, mgl-messaging, and (optionally) mgl-storage, mgl-notification, mgl-event-bus
- Sibling checkouts used by local `file:` and `replace` links:
  - `../mgl-event-bus`
  - `../../mgl-common-ui.js`
  - `../../mgl-web-ime`
  - `../../richtext-editor.js`
  - `../../mgl-messaging` (frontend MessagingClient SDK)

Register an mgl-id OAuth client whose `redirect_uris` include the BFF callback, for example `http://127.0.0.1:4002/auth/mgl/callback`.

## Backend

```bash
cp .env.example .env
# Fill DATABASE_URL, SESSION_SECRET, mgl-id, and mgl-messaging credentials
```

The server reads process environment variables; it does not load `.env` by itself:

```bash
set -a && source .env && set +a
make migrate
make run
```

The server listens on `SERVER_ADDR` (default `:4002`). `./run.sh` loads `.env.test` instead of `.env`. Production binary: `make build` → `bin/xamt-server`. Tests: `make test`.

### Backend environment

| Variable | Purpose |
| --- | --- |
| `SERVER_ADDR` | HTTP listen address |
| `DATABASE_URL` | PostgreSQL connection string |
| `FRONTEND_URL` | Browser origin used after OAuth login |
| `CORS_ALLOWED_ORIGINS` | Credentialed CORS allowlist (`*` is rejected) |
| `SESSION_SECRET` | Cookie encryption secret, at least 32 characters |
| `SECURE_COOKIE` | Set `true` when serving over HTTPS |
| `MGL_ID_BASE_URL` / `MGL_ID_PUBLIC_URL` | Internal and public mgl-id URLs |
| `MGL_ID_CLIENT_ID` / `MGL_ID_CLIENT_SECRET` / `MGL_ID_REDIRECT_URI` | OAuth client |
| `MGL_MESSAGING_INTERNAL_URL` / `MGL_MESSAGING_SERVICE_NAME` / `MGL_MESSAGING_SERVICE_TOKEN` | Internal mgl-messaging API |
| `SYSTEM_SENDER_ID` | User id used for system / notice messages |
| `EVENT_BUS_ENABLED` | Enable NATS event-bus consumers |
| `MGL_EVENT_BUS_*` | Event-bus connection |
| `EVENT_ROUTES_CONFIG` | Path to the declarative routes JSON |
| `XAMT_ADMIN_USER_IDS` | Comma-separated mgl-id UUIDs allowed to bind `admin_only` subjects |
| `NOTIFICATION_BASE_URL` / `NOTIFICATION_SERVICE_NAME` / `NOTIFICATION_SERVICE_TOKEN` | Optional mgl-notification dispatch; empty URL skips it |

### HTTP API

Public / cookie endpoints:

- `GET /health` — liveness
- `GET /auth/login` — redirect to mgl-id
- `GET /auth/mgl/callback` — OAuth callback
- `GET /api/v1/auth/session` — exchange the session cookie for an access token
- `POST /api/v1/auth/logout` — clear the session

Authenticated REST (`Authorization: Bearer <mgl-id access token>`):

- `/api/v1/servers*` — servers, members, invites
- `/api/v1/channels*` — channels, reactions, notify, integrations
- `GET /api/v1/events/subjects` — event subjects available to bind
- `POST /api/v1/users/batch` — batch user profiles for message authors

## Frontend (`xamt-web`)

Vertical traditional Mongolian UI built with `mgl-common-ui`, `mgl-web-ime`, and `mongolian-editor`. The workspace is a light, four-column layout: servers, channels, messages, and members, plus search and notification drawers.

```bash
cd xamt-web
cp .env.example .env
npm install
npm run dev
```

The dev server listens on `http://127.0.0.1:5173`. Attachment uploads go through the Vite `/storage` proxy so the browser origin avoids a CORS preflight.

Production build:

```bash
cd xamt-web
npm run build
npm run preview
```

### Frontend environment

| Variable | Purpose |
| --- | --- |
| `VITE_XAMT_API_URL` | Xamt BFF (default `http://127.0.0.1:4002`) |
| `VITE_MESSAGING_URL` | mgl-messaging (default `http://127.0.0.1:4003`) |
| `VITE_STORAGE_URL` | mgl-storage; proxied as `/storage` in development |
| `VITE_IME_BASE_URL` | mgl-web-ime assets |
| `VITE_NOTIFICATION_BASE_URL` | mgl-notification |

Local packages are mounted with:

- `mgl-common-ui` → `file:../../mgl-common-ui.js`
- `mgl-web-ime` → `file:../../mgl-web-ime`
- `mongolian-editor` → `file:../../richtext-editor.js`

Confirm that the mgl-id Xamt `redirect_uris` contain the BFF callback URL used in `MGL_ID_REDIRECT_URI`.

## Event notices

Edit `configs/event_routes.example.json` (or bind a subject from the Integrations dialog in the UI). No extra application code is required to turn an ecosystem event into a channel notice.

Each route declares:

- `stream` and `subjects` — what to consume from the event bus
- `title_field`, `body_template`, `link_field`, `link_label` — how to render the notice
- `admin_only` — hide the subject from non-admin users

Set `EVENT_BUS_ENABLED=true` so the BFF can sync identities and deliver bound notices. Channel owners (or admins, for `admin_only` subjects) bind subjects under `/api/v1/channels/{channel_id}/integrations`.
