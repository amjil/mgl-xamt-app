package ws

import (
	"encoding/json"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"xamt-server/internal/domain"
)

type wsEventEnvelope struct {
	Op    string          `json:"op"`
	Topic string          `json:"topic"`
	Type  string          `json:"type"`
	Data  json.RawMessage `json:"data"`
}

func newMockClient(userID, username, tokenHash string) (*Client, *atomic.Int32) {
	var closedCode atomic.Int32
	c := &Client{
		user: domain.UserDTO{
			ID:          userID,
			Username:    username,
			DisplayName: username,
			GlobalRole:  "user",
		},
		tokenHash: tokenHash,
		send:      make(chan []byte, 32),
		servers:   make(map[string]struct{}),
		channels:  make(map[string]string),
		closeFn: func(code int, _ string) {
			closedCode.Store(int32(code))
		},
	}
	return c, &closedCode
}

func readEvent(t *testing.T, c *Client) wsEventEnvelope {
	t.Helper()
	select {
	case raw := <-c.send:
		var env wsEventEnvelope
		if err := json.Unmarshal(raw, &env); err != nil {
			t.Fatalf("unmarshal event: %v", err)
		}
		return env
	case <-time.After(500 * time.Millisecond):
		t.Fatal("timed out waiting for websocket event")
		return wsEventEnvelope{}
	}
}

func assertNoEvent(t *testing.T, c *Client) {
	t.Helper()
	select {
	case raw := <-c.send:
		t.Fatalf("unexpected event delivered: %s", string(raw))
	case <-time.After(40 * time.Millisecond):
	}
}

func TestHubMultiDevicePresenceRefCount(t *testing.T) {
	hub := NewHub()
	const channelID = "ch-1"

	observer, _ := newMockClient("u-obs", "observer", "hash-obs")
	tab1, _ := newMockClient("u-alice", "alice", "hash-alice-1")
	tab2, _ := newMockClient("u-alice", "alice", "hash-alice-2")

	// Observer joins first
	online, _ := hub.SubscribeChannel(observer, channelID)
	if len(online) != 1 {
		t.Fatalf("expected 1 online user, got %d", len(online))
	}
	_ = readEvent(t, observer) // self presence.diff join

	// Alice opens tab 1 -> observer must receive presence.diff join
	online, _ = hub.SubscribeChannel(tab1, channelID)
	if len(online) != 2 {
		t.Fatalf("expected 2 online users, got %d", len(online))
	}
	ev := readEvent(t, observer)
	if ev.Type != "presence.diff" {
		t.Fatalf("expected presence.diff, got %q", ev.Type)
	}
	_ = readEvent(t, tab1)

	// Alice opens tab 2 -> refcount becomes 2, no duplicate join broadcast
	online, _ = hub.SubscribeChannel(tab2, channelID)
	if len(online) != 2 {
		t.Fatalf("expected 2 unique online users, got %d", len(online))
	}
	assertNoEvent(t, observer)

	// Alice closes tab 1 -> still online on tab 2, must NOT broadcast leave
	hub.UnsubscribeChannel(tab1, channelID)
	assertNoEvent(t, observer)

	// Alice closes tab 2 -> refcount hits 0, must broadcast presence.diff leave
	hub.UnsubscribeChannel(tab2, channelID)
	ev = readEvent(t, observer)
	if ev.Type != "presence.diff" {
		t.Fatalf("expected presence.diff leave, got %q", ev.Type)
	}
	var diff struct {
		Joins  []PresenceUser `json:"joins"`
		Leaves []PresenceUser `json:"leaves"`
	}
	if err := json.Unmarshal(ev.Data, &diff); err != nil {
		t.Fatalf("unmarshal presence.diff: %v", err)
	}
	if len(diff.Leaves) != 1 || diff.Leaves[0].ID != "u-alice" {
		t.Fatalf("expected alice in leaves, got %+v", diff.Leaves)
	}
}

func TestHubTypingDedupAndClearOnLeave(t *testing.T) {
	hub := NewHub()
	const channelID = "ch-typing"

	observer, _ := newMockClient("u-obs", "observer", "hash-obs")
	alice, _ := newMockClient("u-alice", "alice", "hash-alice")

	hub.SubscribeChannel(observer, channelID)
	_ = readEvent(t, observer)
	hub.SubscribeChannel(alice, channelID)
	_ = readEvent(t, observer)
	_ = readEvent(t, alice)

	// First typing=true broadcasts once
	hub.SetTyping(channelID, alice.user, true)
	ev := readEvent(t, observer)
	if ev.Type != "typing.diff" {
		t.Fatalf("expected typing.diff, got %q", ev.Type)
	}
	_ = readEvent(t, alice)

	// Repeated typing=true refreshes timer without duplicate broadcast
	hub.SetTyping(channelID, alice.user, true)
	assertNoEvent(t, observer)

	// Leaving channel automatically clears typing and emits typing.diff leave
	hub.UnsubscribeChannel(alice, channelID)
	ev1 := readEvent(t, observer)
	ev2 := readEvent(t, observer)
	types := map[string]bool{ev1.Type: true, ev2.Type: true}
	if !types["typing.diff"] || !types["presence.diff"] {
		t.Fatalf("expected both typing.diff and presence.diff on leave, got %q and %q", ev1.Type, ev2.Type)
	}
}

func TestHubRevokeSessionClosesAllMatchingClients(t *testing.T) {
	hub := NewHub()

	c1, code1 := newMockClient("u-1", "alice", "shared-token-hash")
	c2, code2 := newMockClient("u-1", "alice", "shared-token-hash")
	other, codeOther := newMockClient("u-2", "bob", "other-token-hash")

	hub.RegisterSession(c1)
	hub.RegisterSession(c2)
	hub.RegisterSession(other)

	hub.RevokeSession("shared-token-hash")

	if code1.Load() != 4003 || code2.Load() != 4003 {
		t.Fatalf("expected both matching sessions closed with 4003, got %d and %d", code1.Load(), code2.Load())
	}
	if codeOther.Load() != 0 {
		t.Fatalf("expected unrelated session untouched, got close code %d", codeOther.Load())
	}
}

func TestHubEvictUserFromServerScopedIsolation(t *testing.T) {
	hub := NewHub()
	target, _ := newMockClient("u-kicked", "kicked", "hash-k")

	// User is subscribed to Server A (ch-a1) and Server B (ch-b1)
	target.servers["srv-a"] = struct{}{}
	target.servers["srv-b"] = struct{}{}
	target.channels["ch-a1"] = "srv-a"
	target.channels["ch-b1"] = "srv-b"

	hub.SubscribeServer(target, "srv-a")
	hub.SubscribeServer(target, "srv-b")
	hub.SubscribeChannel(target, "ch-a1")
	_ = readEvent(t, target)
	hub.SubscribeChannel(target, "ch-b1")
	_ = readEvent(t, target)

	hub.EvictUserFromServer("srv-a", "u-kicked")

	// Server A channel must no longer deliver events
	hub.BroadcastEvent("channel:ch-a1", "message.created", map[string]string{"id": "m-a"})
	assertNoEvent(t, target)

	// Server B channel must still receive events
	hub.BroadcastEvent("channel:ch-b1", "message.created", map[string]string{"id": "m-b"})
	ev := readEvent(t, target)
	if ev.Topic != "channel:ch-b1" || ev.Type != "message.created" {
		t.Fatalf("expected event on srv-b channel, got %+v", ev)
	}
}

func TestHubConcurrentStress(t *testing.T) {
	hub := NewHub()
	var wg sync.WaitGroup

	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			uid := fmt.Sprintf("u-%d", idx)
			c, _ := newMockClient(uid, uid, fmt.Sprintf("hash-%d", idx))
			hub.RegisterSession(c)
			c.channels["ch-stress"] = "srv-1"
			hub.SubscribeChannel(c, "ch-stress")
			hub.SetTyping("ch-stress", c.user, true)
			hub.BroadcastEvent("channel:ch-stress", "message.created", map[string]int{"i": idx})
			hub.SetTyping("ch-stress", c.user, false)
			hub.Unregister(c)
		}(i)
	}

	wg.Wait()
}
