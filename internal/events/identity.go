package events

import (
	"context"
	"fmt"
	"log/slog"

	busclient "github.com/amjil/mgl-event-bus/pkg/client"
	"github.com/amjil/mgl-event-bus/pkg/consumer"
	"github.com/amjil/mgl-event-bus/pkg/event"
	"github.com/amjil/mgl-event-bus/pkg/idempotency"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"xamt/internal/auth"
)

const identityConsumerName = "xamt_identity_sync"

type TokenInvalidator interface {
	InvalidateUser(userID uuid.UUID)
}

func RegisterIdentityConsumer(
	ctx context.Context,
	bus *busclient.Client,
	pool *pgxpool.Pool,
	invalidator TokenInvalidator,
	logger *slog.Logger,
) error {
	idemStore := idempotency.NewStore(pool)

	handler := idempotency.NewTransactionalHandler(
		idemStore,
		identityConsumerName,
		logger,
		func(ctx context.Context, tx pgx.Tx, evt event.Event) error {
			var payload struct {
				UserID      uuid.UUID `json:"user_id"`
				Username    string    `json:"username"`
				DisplayName string    `json:"display_name"`
				AvatarURL   string    `json:"avatar_url"`
				Picture     string    `json:"picture"`
			}
			if err := evt.UnmarshalData(&payload); err != nil {
				return fmt.Errorf("%w: unmarshal identity payload: %v", consumer.ErrPermanent, err)
			}
			if payload.UserID == uuid.Nil {
				return fmt.Errorf("%w: missing user_id", consumer.ErrPermanent)
			}

			switch evt.Type {
			case "mgl.identity.user.registered", "mgl.identity.user.updated":
				avatar := auth.SanitizeAvatarURL(payload.AvatarURL)
				if avatar == "" {
					avatar = auth.SanitizeAvatarURL(payload.Picture)
				}
				_, err := tx.Exec(ctx, `
					INSERT INTO users (user_id, username, display_name, avatar_url, status, updated_at)
					VALUES ($1, $2, $3, $4, 'active', NOW())
					ON CONFLICT (user_id) DO UPDATE
					SET username = COALESCE(NULLIF(EXCLUDED.username, ''), users.username),
					    display_name = COALESCE(NULLIF(EXCLUDED.display_name, ''), users.display_name),
					    avatar_url = COALESCE(NULLIF(EXCLUDED.avatar_url, ''), users.avatar_url),
					    updated_at = NOW()
				`, payload.UserID, payload.Username, payload.DisplayName, avatar)
				return err

			case "mgl.identity.user.disabled", "mgl.identity.user.deleted":
				newStatus := "disabled"
				if evt.Type == "mgl.identity.user.deleted" {
					newStatus = "deleted"
				}
				if _, err := tx.Exec(ctx, `UPDATE users SET status = $2, updated_at = NOW() WHERE user_id = $1`, payload.UserID, newStatus); err != nil {
					return err
				}
				if _, err := tx.Exec(ctx, `DELETE FROM auth_sessions WHERE user_id = $1`, payload.UserID); err != nil {
					return err
				}
				if invalidator != nil {
					invalidator.InvalidateUser(payload.UserID)
				}
				return nil

			case "mgl.identity.session.revoked":
				if _, err := tx.Exec(ctx, `DELETE FROM auth_sessions WHERE user_id = $1`, payload.UserID); err != nil {
					return err
				}
				if invalidator != nil {
					invalidator.InvalidateUser(payload.UserID)
				}
				return nil
			}
			return nil
		},
	)

	_, err := bus.SubscribeDurable(ctx, consumer.Config{
		Stream:      "MGL_IDENTITY",
		DurableName: identityConsumerName,
		FilterSubjects: []string{
			"mgl.identity.user.registered",
			"mgl.identity.user.updated",
			"mgl.identity.user.disabled",
			"mgl.identity.user.deleted",
			"mgl.identity.session.revoked",
		},
		Concurrency: 4,
	}, handler)
	return err
}
