# Xamt

Traditional Mongolian community & realtime chat — servers, channels, and a
vertical-script UI (`mn-Mong`, `vertical-lr`).

**Stack:** Elixir 1.15+ · Phoenix 1.8 / LiveView 1.1 · PostgreSQL · Bandit · PWA ·
`mgl-web-ime.js` · `mongolian-editor.js`

## Features

- Realtime channel chat (text, rich text, image gallery, voice notes, polls)
- Mentions, reactions, pins, reply/edit, server-scoped full-text search
- Public / private servers, invite links, roles & permissions, kick + audit
- Presence, typing indicators, unread watermarks
- Link previews (Open Graph, YouTube, Bilibili)
- Profiles, custom status, system / light / dark theme
- Traditional Mongolian IME + virtual keyboard
- PWA: offline queue + Background Sync, mention Web Push

## Setup

Requires PostgreSQL and [libvips](https://www.libvips.org) for gallery thumbnails
(`brew install vips` or your distro package). If libvips is missing, uploads
still succeed and thumb URLs fall back to the original.

```bash
mix setup
./start.sh   # preferred: loads MGL_ID_* so OIDC login works
# or: mix phx.server  # login stays disabled unless MGL_ID_ENABLED=true is set
```

Open [http://localhost:4002](http://localhost:4002) (or the LAN/Tailscale host in
`start.sh`). Dev binds all interfaces (`0.0.0.0:4002`) so other machines on the
LAN can reach the server. Sign-in is **Mgl ID only** — plain `mix phx.server`
without `MGL_ID_*` leaves the login button disabled.

Demo account (from seeds):

- username: `demo`
- sign-in: Mgl ID only. The seeded row has no Mgl identity, so it cannot sign in as-is; it is only useful as local fixture data.
- role: `creator` (can create servers)
- server: `/servers/mongol-bichig/general`

Before commit: `mix precommit`.

## Environment

| Variable | Notes |
|----------|--------|
| `PORT` | HTTP port (default `4002`) |
| `MGL_ID_ENABLED` | `true` to enable OIDC login |
| `MGL_ID_ISSUER` | Go mgl-id issuer (dev default `http://100.64.0.8:4004`) |
| `MGL_ID_CLIENT_ID` / `MGL_ID_CLIENT_SECRET` | Seeded Xamt OAuth client |
| `MGL_ID_REDIRECT_URI` / `MGL_ID_LINK_REDIRECT_URI` | Must be in the client redirect allow-list |
| `XAMT_IME_BASE_URL` | IME candidate backend (see below) |
| `VAPID_PUBLIC_KEY` / `VAPID_PRIVATE_KEY` | Web Push; required in prod. Generate with `mix web_push_ex.vapid` |
| `VAPID_SUBJECT` | Push subject (default `mailto:admin@xamt.app`) |
| `DATABASE_URL` | Required in prod |
| `SECRET_KEY_BASE` | Required in prod |
| `PHX_HOST` | Prod host (default `example.com`) |
| `PHX_SERVER` | Set `true` when starting a release |
| `PGUSER` / `PGPASSWORD` | Dev/test Postgres (defaults `amjil` / empty) |

IME candidate backend: with `XAMT_IME_BASE_URL` unset, the client uses
`baseUrl: ""`, so candidates are requested on the page origin
(`/api/next_word/`, which nginx can proxy). Set the variable to a full URL
to call another host, or `local` to stay on the bundled dictionary.

## Routes

| Path | Page |
|------|------|
| `/` | Home / discover |
| `/login` | Sign in with Mgl ID (alias of `/users/log-in`) |
| `/admin/users` | Admin: search and edit users (site admin only) |
| `/invite/:code` | Redeem invite |
| `/servers/:server_slug` | Server (redirects to first channel) |
| `/servers/:server_slug/:channel_slug` | Channel chat |
| `/servers/:server_slug/:channel_slug/new` | New channel |
| `/profile/:username` | Profile |
| `/settings` | Profile settings |
| `POST /api/messages/sync` | Offline Background Sync replay |

Dev only: `/dev/dashboard`, `/dev/mailbox`.

## Mongolian input

- Plain inputs: LiveView hook `MongolianIME` or `<mgl-ime>`
- Message composer: `mongolian-editor.js` + `mgl-web-ime.js` (hook `MessageComposer`, `phx-update="ignore"`)

## PWA

Manifest and service worker under `priv/static/pwa/` (`standalone`, scope `/`).

Offline composer messages are stored in IndexedDB and flushed via Background
Sync (`sync-messages` → `POST /api/messages/sync`). Mention notifications use
Web Push when the browser has granted permission.
