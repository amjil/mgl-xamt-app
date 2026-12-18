CREATE TABLE IF NOT EXISTS message_reactions (
    channel_id UUID NOT NULL REFERENCES channels(channel_id) ON DELETE CASCADE,
    message_id UUID NOT NULL,
    user_id    UUID NOT NULL REFERENCES users(user_id) ON DELETE CASCADE,
    emoji      VARCHAR(16) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (channel_id, message_id, user_id, emoji)
);

CREATE INDEX IF NOT EXISTS idx_message_reactions_channel_msg
    ON message_reactions (channel_id, message_id);
