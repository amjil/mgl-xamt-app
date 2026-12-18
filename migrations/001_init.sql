-- Local user profile cache synced from mgl-id
CREATE TABLE IF NOT EXISTS users (
    user_id      UUID PRIMARY KEY,
    username     VARCHAR(64) NOT NULL,
    display_name VARCHAR(128) NOT NULL DEFAULT '',
    avatar_url   TEXT NOT NULL DEFAULT '',
    status       VARCHAR(20) NOT NULL DEFAULT 'active',
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- BFF OAuth2 sessions storing encrypted mgl-id access/refresh tokens
CREATE TABLE IF NOT EXISTS auth_sessions (
    session_hash         VARCHAR(64) PRIMARY KEY,
    user_id              UUID NOT NULL REFERENCES users(user_id) ON DELETE CASCADE,
    access_token_enc     TEXT NOT NULL,
    refresh_token_enc    TEXT NOT NULL DEFAULT '',
    access_expires_at    TIMESTAMPTZ NOT NULL,
    session_expires_at   TIMESTAMPTZ NOT NULL,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_auth_sessions_user ON auth_sessions (user_id);

-- Minimalist Discord-like servers
CREATE TABLE IF NOT EXISTS servers (
    server_id     UUID PRIMARY KEY,
    name          VARCHAR(100) NOT NULL,
    description   TEXT NOT NULL DEFAULT '',
    icon_image_id UUID,
    owner_id      UUID NOT NULL REFERENCES users(user_id),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    archived_at   TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS server_members (
    server_id UUID NOT NULL REFERENCES servers(server_id) ON DELETE CASCADE,
    user_id   UUID NOT NULL REFERENCES users(user_id),
    role      VARCHAR(20) NOT NULL DEFAULT 'member',
    joined_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (server_id, user_id),
    CHECK (role IN ('owner', 'admin', 'member'))
);

CREATE INDEX IF NOT EXISTS idx_server_members_user ON server_members (user_id);

CREATE TABLE IF NOT EXISTS server_invites (
    code       VARCHAR(24) PRIMARY KEY,
    server_id  UUID NOT NULL REFERENCES servers(server_id) ON DELETE CASCADE,
    created_by UUID NOT NULL REFERENCES users(user_id),
    max_uses   INTEGER NOT NULL DEFAULT 0,
    uses       INTEGER NOT NULL DEFAULT 0,
    expires_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Channels map 1:1 to a mgl-messaging conversation_id
CREATE TABLE IF NOT EXISTS channels (
    channel_id                UUID PRIMARY KEY,
    server_id                 UUID NOT NULL REFERENCES servers(server_id) ON DELETE CASCADE,
    messaging_conversation_id UUID NOT NULL UNIQUE,
    name                      VARCHAR(100) NOT NULL,
    topic                     TEXT NOT NULL DEFAULT '',
    position                  INTEGER NOT NULL DEFAULT 0,
    created_by                UUID NOT NULL REFERENCES users(user_id),
    created_at                TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    archived_at               TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_channels_server ON channels (server_id, position ASC)
    WHERE archived_at IS NULL;

-- Generic runtime binding: any mgl-event-bus subject -> target Xamt channel
CREATE TABLE IF NOT EXISTS channel_integrations (
    integration_id UUID PRIMARY KEY,
    channel_id     UUID NOT NULL REFERENCES channels(channel_id) ON DELETE CASCADE,
    event_subject  VARCHAR(255) NOT NULL,
    enabled        BOOLEAN NOT NULL DEFAULT TRUE,
    created_by     UUID NOT NULL REFERENCES users(user_id),
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (channel_id, event_subject)
);

CREATE INDEX IF NOT EXISTS idx_channel_integrations_subject
    ON channel_integrations (event_subject)
    WHERE enabled = TRUE;

-- Standard mgl-event-bus consumer idempotency & outbox tables
CREATE TABLE IF NOT EXISTS consumed_events (
    event_id      VARCHAR(64)  NOT NULL,
    consumer_name VARCHAR(128) NOT NULL,
    consumed_at   TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    PRIMARY KEY (event_id, consumer_name)
);

CREATE INDEX IF NOT EXISTS idx_consumed_events_consumed_at
    ON consumed_events (consumed_at);

CREATE TABLE IF NOT EXISTS outbox_events (
    id              VARCHAR(64)  PRIMARY KEY,
    subject         VARCHAR(255) NOT NULL,
    payload         JSONB        NOT NULL,
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    published_at    TIMESTAMPTZ,
    attempts        INTEGER      NOT NULL DEFAULT 0,
    next_attempt_at TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    last_error      TEXT
);

CREATE INDEX IF NOT EXISTS idx_outbox_events_pending
    ON outbox_events (next_attempt_at ASC, created_at ASC)
    WHERE published_at IS NULL;
