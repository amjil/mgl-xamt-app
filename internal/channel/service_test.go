package channel

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
)

type stubMessagingClient struct {
	addCalls atomic.Int32
}

func (c *stubMessagingClient) CreateChannel(context.Context, uuid.UUID, string, []uuid.UUID) (uuid.UUID, error) {
	return uuid.New(), nil
}

func (c *stubMessagingClient) AddMembers(context.Context, uuid.UUID, uuid.UUID, []uuid.UUID) error {
	c.addCalls.Add(1)
	return nil
}

func (c *stubMessagingClient) RemoveMember(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, string) error {
	return nil
}

func (c *stubMessagingClient) SendNotice(context.Context, uuid.UUID, string, map[string]any) error {
	return nil
}

func TestEnsureMessagingMembership_CacheAndInvalidate(t *testing.T) {
	t.Parallel()

	cli := &stubMessagingClient{}
	svc := NewService(nil, cli, nil, nil)
	userID := uuid.New()
	convID := uuid.New()
	channels := []Channel{{ChannelID: uuid.New(), MessagingConversationID: convID}}

	svc.ensureMessagingMembership(context.Background(), userID, channels)
	svc.ensureMessagingMembership(context.Background(), userID, channels)

	deadline := time.Now().Add(time.Second)
	for cli.addCalls.Load() < 1 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if got := cli.addCalls.Load(); got != 1 {
		t.Fatalf("expected 1 deduplicated AddMembers call, got %d", got)
	}

	svc.InvalidateUserMembership(userID)
	svc.ensureMessagingMembership(context.Background(), userID, channels)

	deadline = time.Now().Add(time.Second)
	for cli.addCalls.Load() < 2 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if got := cli.addCalls.Load(); got != 2 {
		t.Fatalf("expected AddMembers call after invalidation, got %d", got)
	}
}
