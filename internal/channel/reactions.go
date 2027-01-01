package channel

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
)

const maxReactionsPerMessage = 20

// ReactionsMap maps emoji -> ordered list of user IDs who reacted.
type ReactionsMap map[string][]uuid.UUID

// ListReactions returns reactions grouped by message_id -> emoji -> user_ids for a channel.
func (s *Service) ListReactions(ctx context.Context, actorID, channelID uuid.UUID, messageIDs []uuid.UUID) (map[uuid.UUID]ReactionsMap, error) {
	serverID, err := s.serverIDOfChannel(ctx, channelID)
	if err != nil {
		return nil, err
	}
	if _, err := s.memberRole(ctx, actorID, serverID); err != nil {
		return nil, err
	}
	if len(messageIDs) == 0 {
		return map[uuid.UUID]ReactionsMap{}, nil
	}

	rows, err := s.db.Query(ctx, `
		SELECT message_id, emoji, user_id
		FROM message_reactions
		WHERE channel_id = $1 AND message_id = ANY($2)
		ORDER BY created_at ASC
	`, channelID, messageIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make(map[uuid.UUID]ReactionsMap, len(messageIDs))
	for rows.Next() {
		var (
			msgID  uuid.UUID
			emoji  string
			userID uuid.UUID
		)
		if err := rows.Scan(&msgID, &emoji, &userID); err != nil {
			return nil, err
		}
		if out[msgID] == nil {
			out[msgID] = make(ReactionsMap)
		}
		out[msgID][emoji] = append(out[msgID][emoji], userID)
	}
	return out, rows.Err()
}

// ToggleReaction adds or removes actorID's emoji reaction on messageID and returns the updated message reactions.
func (s *Service) ToggleReaction(ctx context.Context, actorID, channelID, messageID uuid.UUID, emoji string) (ReactionsMap, error) {
	emoji = strings.TrimSpace(emoji)
	if messageID == uuid.Nil || emoji == "" || utf8.RuneCountInString(emoji) > 8 || len(emoji) > 16 {
		return nil, ErrInvalidInput
	}

	serverID, err := s.serverIDOfChannel(ctx, channelID)
	if err != nil {
		return nil, err
	}
	if _, err := s.memberRole(ctx, actorID, serverID); err != nil {
		return nil, err
	}

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	tag, err := tx.Exec(ctx, `
		DELETE FROM message_reactions
		WHERE channel_id = $1 AND message_id = $2 AND user_id = $3 AND emoji = $4
	`, channelID, messageID, actorID, emoji)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		var (
			hasEmoji      bool
			distinctCount int
		)
		if err := tx.QueryRow(ctx, `
			SELECT
				EXISTS(SELECT 1 FROM message_reactions WHERE channel_id = $1 AND message_id = $2 AND emoji = $3),
				COUNT(DISTINCT emoji)
			FROM message_reactions
			WHERE channel_id = $1 AND message_id = $2
		`, channelID, messageID, emoji).Scan(&hasEmoji, &distinctCount); err != nil {
			return nil, err
		}
		if !hasEmoji && distinctCount >= maxReactionsPerMessage {
			return nil, fmt.Errorf("%w: max %d reaction types per message", ErrInvalidInput, maxReactionsPerMessage)
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO message_reactions (channel_id, message_id, user_id, emoji)
			VALUES ($1, $2, $3, $4)
			ON CONFLICT DO NOTHING
		`, channelID, messageID, actorID, emoji); err != nil {
			return nil, err
		}
	}

	rows, err := tx.Query(ctx, `
		SELECT emoji, user_id
		FROM message_reactions
		WHERE channel_id = $1 AND message_id = $2
		ORDER BY created_at ASC
	`, channelID, messageID)
	if err != nil {
		return nil, err
	}

	res := make(ReactionsMap)
	for rows.Next() {
		var (
			em  string
			uid uuid.UUID
		)
		if err := rows.Scan(&em, &uid); err != nil {
			rows.Close()
			return nil, err
		}
		res[em] = append(res[em], uid)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return res, nil
}
