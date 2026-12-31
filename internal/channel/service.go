package channel

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"sync"
	"time"

	busevent "github.com/amjil/mgl-event-bus/pkg/event"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"xamt/internal/messagingclient"
	"xamt/internal/notify"
)

var (
	ErrForbidden    = errors.New("forbidden")
	ErrNotFound     = errors.New("not found")
	ErrInvalidInput = errors.New("invalid input")
)

type Channel struct {
	ChannelID               uuid.UUID `json:"channel_id"`
	ServerID                uuid.UUID `json:"server_id"`
	MessagingConversationID uuid.UUID `json:"messaging_conversation_id"`
	Name                    string    `json:"name"`
	Topic                   string    `json:"topic"`
	Position                int       `json:"position"`
	CreatedAt               time.Time `json:"created_at"`
}

type Integration struct {
	IntegrationID uuid.UUID `json:"integration_id"`
	ChannelID     uuid.UUID `json:"channel_id"`
	EventSubject  string    `json:"event_subject"`
	Enabled       bool      `json:"enabled"`
	CreatedAt     time.Time `json:"created_at"`
}

type SubjectAccessPolicy interface {
	IsAdminOnlySubject(subject string) bool
}

type Notifier interface {
	Dispatch(ctx context.Context, req notify.DispatchRequest) error
}

type ChannelIndexItem struct {
	ServerID                uuid.UUID `json:"server_id"`
	ChannelID               uuid.UUID `json:"channel_id"`
	Name                    string    `json:"name"`
	MessagingConversationID uuid.UUID `json:"messaging_conversation_id"`
}

type MessageNotifyInput struct {
	Type             string      `json:"type"` // "message.new" | "message.reply" | "message.mention"
	RecipientUserIDs []uuid.UUID `json:"recipient_user_ids,omitempty"`
	ExcludeUserIDs   []uuid.UUID `json:"exclude_user_ids,omitempty"`
	MessageID        string      `json:"message_id"`
	ActorName        string      `json:"actor_name"`
	Excerpt          string      `json:"excerpt"`
}

const (
	membershipCacheTTL = 10 * time.Minute
	maxMembershipUsers = 5000
	notifyConcurrency  = 16
)

type Service struct {
	db            *pgxpool.Pool
	msgCli        messagingclient.Client
	subjectPolicy SubjectAccessPolicy
	notifier      Notifier

	membershipMu     sync.Mutex
	membershipSynced map[uuid.UUID]map[uuid.UUID]time.Time
	notifySem        chan struct{}
}

func NewService(db *pgxpool.Pool, msgCli messagingclient.Client, subjectPolicy SubjectAccessPolicy, notifier Notifier) *Service {
	return &Service{
		db:               db,
		msgCli:           msgCli,
		subjectPolicy:    subjectPolicy,
		notifier:         notifier,
		membershipSynced: make(map[uuid.UUID]map[uuid.UUID]time.Time),
		notifySem:        make(chan struct{}, notifyConcurrency),
	}
}

func (s *Service) isAdminOnlySubject(subject string) bool {
	return s.subjectPolicy != nil && s.subjectPolicy.IsAdminOnlySubject(subject)
}

func (s *Service) ListByServer(ctx context.Context, actorID, serverID uuid.UUID) ([]Channel, error) {
	if _, err := s.memberRole(ctx, actorID, serverID); err != nil {
		return nil, err
	}
	rows, err := s.db.Query(ctx, `
		SELECT channel_id, server_id, messaging_conversation_id, name, topic, position, created_at
		FROM channels
		WHERE server_id = $1 AND archived_at IS NULL
		ORDER BY position ASC, created_at ASC
	`, serverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]Channel, 0)
	for rows.Next() {
		var c Channel
		if err := rows.Scan(&c.ChannelID, &c.ServerID, &c.MessagingConversationID, &c.Name, &c.Topic, &c.Position, &c.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	s.ensureMessagingMembership(ctx, actorID, out)
	return out, nil
}

func (s *Service) Create(ctx context.Context, actorID, serverID uuid.UUID, name, topic string) (*Channel, error) {
	role, err := s.memberRole(ctx, actorID, serverID)
	if err != nil {
		return nil, err
	}
	if role != "owner" && role != "admin" {
		return nil, ErrForbidden
	}

	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > 100 {
		return nil, ErrInvalidInput
	}

	// Collect current server members so the new channel is immediately accessible to everyone in the server.
	rows, err := s.db.Query(ctx, `SELECT user_id FROM server_members WHERE server_id = $1`, serverID)
	if err != nil {
		return nil, err
	}
	var memberIDs []uuid.UUID
	for rows.Next() {
		var uid uuid.UUID
		if err := rows.Scan(&uid); err != nil {
			rows.Close()
			return nil, err
		}
		memberIDs = append(memberIDs, uid)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	convID, err := s.msgCli.CreateChannel(ctx, actorID, name, memberIDs)
	if err != nil {
		return nil, err
	}

	ch := &Channel{
		ChannelID:               uuid.New(),
		ServerID:                serverID,
		MessagingConversationID: convID,
		Name:                    name,
		Topic:                   strings.TrimSpace(topic),
	}

	err = s.db.QueryRow(ctx, `
		INSERT INTO channels (channel_id, server_id, messaging_conversation_id, name, topic, position, created_by)
		VALUES (
			$1, $2, $3, $4, $5,
			COALESCE((SELECT MAX(position) + 1 FROM channels WHERE server_id = $2 AND archived_at IS NULL), 0),
			$6
		)
		RETURNING position, created_at
	`, ch.ChannelID, ch.ServerID, ch.MessagingConversationID, ch.Name, ch.Topic, actorID).Scan(&ch.Position, &ch.CreatedAt)
	if err != nil {
		return nil, err
	}
	return ch, nil
}

func (s *Service) Archive(ctx context.Context, actorID, channelID uuid.UUID) error {
	serverID, err := s.serverIDOfChannel(ctx, channelID)
	if err != nil {
		return err
	}
	role, err := s.memberRole(ctx, actorID, serverID)
	if err != nil {
		return err
	}
	if role != "owner" && role != "admin" {
		return ErrForbidden
	}

	_, err = s.db.Exec(ctx, `UPDATE channels SET archived_at = NOW() WHERE channel_id = $1 AND archived_at IS NULL`, channelID)
	return err
}

func (s *Service) Update(ctx context.Context, actorID, channelID uuid.UUID, name, topic string) (*Channel, error) {
	serverID, err := s.serverIDOfChannel(ctx, channelID)
	if err != nil {
		return nil, err
	}
	role, err := s.memberRole(ctx, actorID, serverID)
	if err != nil {
		return nil, err
	}
	if role != "owner" && role != "admin" {
		return nil, ErrForbidden
	}

	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > 100 {
		return nil, ErrInvalidInput
	}

	var ch Channel
	err = s.db.QueryRow(ctx, `
		UPDATE channels
		SET name = $2, topic = $3
		WHERE channel_id = $1 AND archived_at IS NULL
		RETURNING channel_id, server_id, messaging_conversation_id, name, topic, position, created_at
	`, channelID, name, strings.TrimSpace(topic)).Scan(
		&ch.ChannelID, &ch.ServerID, &ch.MessagingConversationID, &ch.Name, &ch.Topic, &ch.Position, &ch.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &ch, nil
}

// BindEventSubject binds any valid mgl-event-bus concrete subject to receive notices in channelID.
func (s *Service) BindEventSubject(ctx context.Context, actorID uuid.UUID, isSystemAdmin bool, channelID uuid.UUID, eventSubject string) (*Integration, error) {
	eventSubject = strings.TrimSpace(eventSubject)
	if err := busevent.ValidateSubject(eventSubject); err != nil {
		return nil, ErrInvalidInput
	}

	serverID, err := s.serverIDOfChannel(ctx, channelID)
	if err != nil {
		return nil, err
	}
	role, err := s.memberRole(ctx, actorID, serverID)
	if err != nil {
		return nil, err
	}
	if role != "owner" && role != "admin" {
		return nil, ErrForbidden
	}
	if s.isAdminOnlySubject(eventSubject) && !isSystemAdmin {
		return nil, ErrForbidden
	}

	integ := &Integration{
		IntegrationID: uuid.New(),
		ChannelID:     channelID,
		EventSubject:  eventSubject,
		Enabled:       true,
	}
	err = s.db.QueryRow(ctx, `
		INSERT INTO channel_integrations (integration_id, channel_id, event_subject, enabled, created_by)
		VALUES ($1, $2, $3, TRUE, $4)
		ON CONFLICT (channel_id, event_subject)
		DO UPDATE SET enabled = TRUE
		RETURNING integration_id, created_at
	`, integ.IntegrationID, integ.ChannelID, integ.EventSubject, actorID).Scan(&integ.IntegrationID, &integ.CreatedAt)
	if err != nil {
		return nil, err
	}
	return integ, nil
}

func (s *Service) UnbindEventSubject(ctx context.Context, actorID uuid.UUID, isSystemAdmin bool, channelID, integrationID uuid.UUID) error {
	serverID, err := s.serverIDOfChannel(ctx, channelID)
	if err != nil {
		return err
	}
	role, err := s.memberRole(ctx, actorID, serverID)
	if err != nil {
		return err
	}
	if role != "owner" && role != "admin" {
		return ErrForbidden
	}

	var eventSubject string
	err = s.db.QueryRow(ctx, `
		SELECT event_subject
		FROM channel_integrations
		WHERE integration_id = $1 AND channel_id = $2
	`, integrationID, channelID).Scan(&eventSubject)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if s.isAdminOnlySubject(eventSubject) && !isSystemAdmin {
		return ErrForbidden
	}

	_, err = s.db.Exec(ctx, `DELETE FROM channel_integrations WHERE integration_id = $1 AND channel_id = $2`, integrationID, channelID)
	return err
}

func (s *Service) ListIntegrations(ctx context.Context, actorID uuid.UUID, isSystemAdmin bool, channelID uuid.UUID) ([]Integration, error) {
	serverID, err := s.serverIDOfChannel(ctx, channelID)
	if err != nil {
		return nil, err
	}
	if _, err := s.memberRole(ctx, actorID, serverID); err != nil {
		return nil, err
	}

	rows, err := s.db.Query(ctx, `
		SELECT integration_id, channel_id, event_subject, enabled, created_at
		FROM channel_integrations
		WHERE channel_id = $1
		ORDER BY created_at ASC
	`, channelID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]Integration, 0)
	for rows.Next() {
		var i Integration
		if err := rows.Scan(&i.IntegrationID, &i.ChannelID, &i.EventSubject, &i.Enabled, &i.CreatedAt); err != nil {
			return nil, err
		}
		if !isSystemAdmin && s.isAdminOnlySubject(i.EventSubject) {
			continue
		}
		out = append(out, i)
	}
	return out, rows.Err()
}

func (s *Service) memberRole(ctx context.Context, userID, serverID uuid.UUID) (string, error) {
	var role string
	err := s.db.QueryRow(ctx, `
		SELECT m.role
		FROM server_members m
		JOIN servers s ON s.server_id = m.server_id
		WHERE m.server_id = $1 AND m.user_id = $2 AND s.archived_at IS NULL
	`, serverID, userID).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrForbidden
	}
	return role, err
}

func (s *Service) serverIDOfChannel(ctx context.Context, channelID uuid.UUID) (uuid.UUID, error) {
	var serverID uuid.UUID
	err := s.db.QueryRow(ctx, `SELECT server_id FROM channels WHERE channel_id = $1 AND archived_at IS NULL`, channelID).Scan(&serverID)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, ErrNotFound
	}
	return serverID, err
}

// ListMyChannels returns all active channels across all servers the user belongs to,
// enabling cross-server unread badge aggregation before individual servers are opened.
func (s *Service) ListMyChannels(ctx context.Context, userID uuid.UUID) ([]ChannelIndexItem, error) {
	rows, err := s.db.Query(ctx, `
		SELECT c.server_id, c.channel_id, c.name, c.messaging_conversation_id
		FROM channels c
		JOIN servers srv ON srv.server_id = c.server_id
		JOIN server_members m ON m.server_id = c.server_id
		WHERE m.user_id = $1
		  AND srv.archived_at IS NULL
		  AND c.archived_at IS NULL
		ORDER BY c.server_id ASC, c.created_at ASC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]ChannelIndexItem, 0)
	for rows.Next() {
		var item ChannelIndexItem
		if err := rows.Scan(&item.ServerID, &item.ChannelID, &item.Name, &item.MessagingConversationID); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	channels := make([]Channel, 0, len(out))
	for _, item := range out {
		channels = append(channels, Channel{
			ChannelID:               item.ChannelID,
			ServerID:                item.ServerID,
			MessagingConversationID: item.MessagingConversationID,
			Name:                    item.Name,
		})
	}
	s.ensureMessagingMembership(ctx, userID, channels)
	return out, nil
}

// InvalidateUserMembership clears cached messaging membership entries for userID
// (called when a user leaves or is removed from a server).
func (s *Service) InvalidateUserMembership(userID uuid.UUID) {
	if userID == uuid.Nil {
		return
	}
	s.membershipMu.Lock()
	delete(s.membershipSynced, userID)
	s.membershipMu.Unlock()
}

// ensureMessagingMembership best-effort repairs channel conversation membership
// for a server member with a per-(user, conversation) TTL cache to avoid repeated RPCs.
func (s *Service) ensureMessagingMembership(_ context.Context, userID uuid.UUID, channels []Channel) {
	if s.msgCli == nil || userID == uuid.Nil || len(channels) == 0 {
		return
	}

	now := time.Now()
	var pending []uuid.UUID

	s.membershipMu.Lock()
	if len(s.membershipSynced) >= maxMembershipUsers {
		for uid, convMap := range s.membershipSynced {
			for cid, exp := range convMap {
				if !now.Before(exp) {
					delete(convMap, cid)
				}
			}
			if len(convMap) == 0 {
				delete(s.membershipSynced, uid)
			}
		}
		if len(s.membershipSynced) >= maxMembershipUsers {
			clear(s.membershipSynced)
		}
	}

	userMap := s.membershipSynced[userID]
	if userMap == nil {
		userMap = make(map[uuid.UUID]time.Time, len(channels))
		s.membershipSynced[userID] = userMap
	}

	for _, ch := range channels {
		convID := ch.MessagingConversationID
		if convID == uuid.Nil {
			continue
		}
		if exp, ok := userMap[convID]; ok && now.Before(exp) {
			continue
		}
		userMap[convID] = now.Add(membershipCacheTTL)
		pending = append(pending, convID)
	}
	s.membershipMu.Unlock()

	if len(pending) == 0 {
		return
	}

	go func() {
		bgCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		for _, convID := range pending {
			if err := s.msgCli.AddMembers(bgCtx, convID, userID, []uuid.UUID{userID}); err != nil {
				s.membershipMu.Lock()
				if m := s.membershipSynced[userID]; m != nil {
					delete(m, convID)
				}
				s.membershipMu.Unlock()
			}
		}
	}()
}

const maxNotifyRecipients = 50

// NotifyMessageEvent validates server membership, resolves the authoritative actor name,
// strips self-notifications, and dispatches a channel-scoped notification.
func (s *Service) NotifyMessageEvent(ctx context.Context, actorID, channelID uuid.UUID, in MessageNotifyInput) error {
	if s.notifier == nil {
		return nil
	}
	if in.Type != "message.new" && in.Type != "message.reply" && in.Type != "message.mention" {
		return ErrInvalidInput
	}
	in.MessageID = strings.TrimSpace(in.MessageID)
	if _, err := uuid.Parse(in.MessageID); err != nil {
		return ErrInvalidInput
	}
	if in.Type != "message.new" && (len(in.RecipientUserIDs) == 0 || len(in.RecipientUserIDs) > maxNotifyRecipients) {
		return ErrInvalidInput
	}

	var serverID uuid.UUID
	var channelName string
	err := s.db.QueryRow(ctx, `
		SELECT server_id, name
		FROM channels
		WHERE channel_id = $1 AND archived_at IS NULL
	`, channelID).Scan(&serverID, &channelName)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if _, err := s.memberRole(ctx, actorID, serverID); err != nil {
		return err
	}

	var recipients []uuid.UUID
	if in.Type == "message.new" {
		excluded := make([]uuid.UUID, 0, len(in.ExcludeUserIDs)+1)
		excluded = append(excluded, actorID)
		for _, id := range in.ExcludeUserIDs {
			if id != uuid.Nil {
				excluded = append(excluded, id)
			}
		}
		rows, err := s.db.Query(ctx, `
			SELECT user_id
			FROM server_members
			WHERE server_id = $1 AND NOT (user_id = ANY($2))
		`, serverID, excluded)
		if err != nil {
			return err
		}
		for rows.Next() {
			var uid uuid.UUID
			if scanErr := rows.Scan(&uid); scanErr != nil {
				rows.Close()
				return scanErr
			}
			recipients = append(recipients, uid)
		}
		rows.Close()
		if err := rows.Err(); err != nil || len(recipients) == 0 {
			return err
		}
	} else {
		seen := make(map[uuid.UUID]struct{}, len(in.RecipientUserIDs))
		candidates := make([]uuid.UUID, 0, len(in.RecipientUserIDs))
		for _, id := range in.RecipientUserIDs {
			if id == uuid.Nil || id == actorID {
				continue
			}
			if _, dup := seen[id]; dup {
				continue
			}
			seen[id] = struct{}{}
			candidates = append(candidates, id)
		}
		if len(candidates) == 0 {
			return nil
		}

		rows, err := s.db.Query(ctx, `
			SELECT user_id
			FROM server_members
			WHERE server_id = $1 AND user_id = ANY($2)
		`, serverID, candidates)
		if err != nil {
			return err
		}
		for rows.Next() {
			var uid uuid.UUID
			if scanErr := rows.Scan(&uid); scanErr != nil {
				rows.Close()
				return scanErr
			}
			recipients = append(recipients, uid)
		}
		rows.Close()
		if err := rows.Err(); err != nil || len(recipients) == 0 {
			return err
		}
	}

	var actorName string
	_ = s.db.QueryRow(ctx, `
		SELECT COALESCE(
			NULLIF(BTRIM(m.nickname), ''),
			NULLIF(BTRIM(u.display_name), ''),
			u.username
		)
		FROM users u
		LEFT JOIN server_members m ON m.server_id = $2 AND m.user_id = u.user_id
		WHERE u.user_id = $1
	`, actorID, serverID).Scan(&actorName)
	actorName = strings.TrimSpace(actorName)
	if actorName == "" {
		actorName = "ᠬᠠᠮᠲᠤ"
	}

	title := actorName + " · #" + channelName
	priority := "normal"
	switch in.Type {
	case "message.mention":
		title = actorName + " ᠲᠠᠨ\u202Fᠢ ᠳᠤᠷᠠᠳᠪᠠ · #" + channelName
		priority = "high"
	case "message.reply":
		title = actorName + " ᠬᠠᠷᠢᠭᠤᠯᠪᠠ · #" + channelName
		priority = "high"
	}

	body := strings.TrimSpace(in.Excerpt)
	if len([]rune(body)) > 160 {
		body = string([]rune(body)[:160]) + "…"
	}

	select {
	case s.notifySem <- struct{}{}:
	default:
		slog.Warn("channel notification queue full; skipping dispatch",
			"channel_id", channelID, "type", in.Type, "message_id", in.MessageID)
		return nil
	}

	go func() {
		defer func() { <-s.notifySem }()
		runCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		const batchSize = 200
		for start := 0; start < len(recipients); start += batchSize {
			end := min(start+batchSize, len(recipients))
			if err := s.notifier.Dispatch(runCtx, notify.DispatchRequest{
				NotificationType: in.Type,
				RecipientUserIDs: recipients[start:end],
				ScopeKey:         "ch:" + channelID.String(),
				ActorID:          &actorID,
				Target: &notify.Target{
					Type: "channel",
					ID:   channelID.String(),
				},
				Title:    title,
				Body:     body,
				DeepLink: fmt.Sprintf("/servers/%s/channels/%s?message_id=%s", serverID.String(), channelID.String(), url.QueryEscape(in.MessageID)),
				Metadata: map[string]any{
					"server_id":    serverID.String(),
					"channel_id":   channelID.String(),
					"channel_name": channelName,
					"message_id":   in.MessageID,
				},
				DedupKey: fmt.Sprintf("xamt:%s:%s", in.Type, in.MessageID),
				Priority: priority,
			}); err != nil {
				slog.Warn("dispatch channel notification failed",
					"channel_id", channelID, "type", in.Type, "error", err)
			}
		}
	}()
	return nil
}
