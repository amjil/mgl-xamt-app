package ws

import (
	"encoding/json"
	"sync"
	"time"

	"xamt-server/internal/domain"
)

type PresenceUser struct {
	ID          string  `json:"id"`
	Username    string  `json:"username"`
	DisplayName string  `json:"display_name"`
	Avatar      *string `json:"avatar"`
	StatusEmoji *string `json:"status_emoji"`
	StatusText  *string `json:"status_text"`
	GlobalRole  string  `json:"global_role"`
}

type TypingEntry struct {
	UserID      string `json:"user_id"`
	DisplayName string `json:"display_name"`
}

type Client struct {
	user      domain.UserDTO
	tokenHash string
	send      chan []byte
	closeFn   func(code int, reason string)

	mu       sync.Mutex
	servers  map[string]struct{}
	channels map[string]string // channelID -> serverID
}

func (c *Client) trySend(payload []byte) {
	select {
	case c.send <- payload:
	default:
		// Drop slow consumer frame instead of stalling the hub
	}
}

type Hub struct {
	mu       sync.RWMutex
	topics   map[string]map[*Client]struct{}
	sessions map[string]map[*Client]struct{} // tokenHash -> clients

	// channelID -> userID -> active connection count
	presenceCount map[string]map[string]int
	presenceMeta  map[string]PresenceUser

	// channelID -> userID -> expiry timer
	typingTimers map[string]map[string]*time.Timer
	typingMeta   map[string]map[string]TypingEntry
}

func NewHub() *Hub {
	return &Hub{
		topics:        make(map[string]map[*Client]struct{}),
		sessions:      make(map[string]map[*Client]struct{}),
		presenceCount: make(map[string]map[string]int),
		presenceMeta:  make(map[string]PresenceUser),
		typingTimers:  make(map[string]map[string]*time.Timer),
		typingMeta:    make(map[string]map[string]TypingEntry),
	}
}

func (h *Hub) RegisterSession(c *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.sessions[c.tokenHash] == nil {
		h.sessions[c.tokenHash] = make(map[*Client]struct{})
	}
	h.sessions[c.tokenHash][c] = struct{}{}
}

func (h *Hub) RevokeSession(tokenHash string) {
	h.mu.RLock()
	clients := make([]*Client, 0, len(h.sessions[tokenHash]))
	for c := range h.sessions[tokenHash] {
		clients = append(clients, c)
	}
	h.mu.RUnlock()

	for _, c := range clients {
		c.closeFn(4003, "session_revoked")
	}
}

func (h *Hub) SubscribeServer(c *Client, serverID string) {
	topic := "server:" + serverID
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.topics[topic] == nil {
		h.topics[topic] = make(map[*Client]struct{})
	}
	h.topics[topic][c] = struct{}{}
}

func (h *Hub) UnsubscribeServer(c *Client, serverID string) {
	topic := "server:" + serverID
	h.mu.Lock()
	defer h.mu.Unlock()

	if set := h.topics[topic]; set != nil {
		delete(set, c)
		if len(set) == 0 {
			delete(h.topics, topic)
		}
	}
}

// SubscribeChannel joins the channel topic, increments presence, and returns
// the current online/typing snapshot for the joining client.
func (h *Hub) SubscribeChannel(c *Client, channelID string) ([]PresenceUser, []TypingEntry) {
	topic := "channel:" + channelID
	u := PresenceUser{
		ID:          c.user.ID,
		Username:    c.user.Username,
		DisplayName: c.user.EffectiveDisplayName(),
		Avatar:      c.user.Avatar,
		StatusEmoji: c.user.StatusEmoji,
		StatusText:  c.user.StatusText,
		GlobalRole:  c.user.GlobalRole,
	}

	var shouldBroadcastJoin bool

	h.mu.Lock()
	if h.topics[topic] == nil {
		h.topics[topic] = make(map[*Client]struct{})
	}
	h.topics[topic][c] = struct{}{}

	if h.presenceCount[channelID] == nil {
		h.presenceCount[channelID] = make(map[string]int)
	}
	h.presenceCount[channelID][u.ID]++
	h.presenceMeta[u.ID] = u
	if h.presenceCount[channelID][u.ID] == 1 {
		shouldBroadcastJoin = true
	}

	online := make([]PresenceUser, 0, len(h.presenceCount[channelID]))
	for uid := range h.presenceCount[channelID] {
		if meta, ok := h.presenceMeta[uid]; ok {
			online = append(online, meta)
		}
	}

	typing := make([]TypingEntry, 0, len(h.typingMeta[channelID]))
	for _, entry := range h.typingMeta[channelID] {
		typing = append(typing, entry)
	}
	h.mu.Unlock()

	if shouldBroadcastJoin {
		h.BroadcastEvent(topic, "presence.diff", map[string]any{
			"joins":  []PresenceUser{u},
			"leaves": []PresenceUser{},
		})
	}

	return online, typing
}

func (h *Hub) UnsubscribeChannel(c *Client, channelID string) {
	topic := "channel:" + channelID
	uid := c.user.ID

	var leftUser *PresenceUser

	h.mu.Lock()
	if set := h.topics[topic]; set != nil {
		delete(set, c)
		if len(set) == 0 {
			delete(h.topics, topic)
		}
	}

	if counts := h.presenceCount[channelID]; counts != nil {
		if counts[uid] <= 1 {
			delete(counts, uid)
			if meta, ok := h.presenceMeta[uid]; ok {
				copyMeta := meta
				leftUser = &copyMeta
			}
		} else {
			counts[uid]--
		}
		if len(counts) == 0 {
			delete(h.presenceCount, channelID)
		}
	}
	h.mu.Unlock()

	if leftUser != nil {
		h.SetTyping(channelID, c.user, false)
		h.BroadcastEvent(topic, "presence.diff", map[string]any{
			"joins":  []PresenceUser{},
			"leaves": []PresenceUser{*leftUser},
		})
	}
}

func (h *Hub) SetTyping(channelID string, user domain.UserDTO, active bool) {
	topic := "channel:" + channelID
	entry := TypingEntry{UserID: user.ID, DisplayName: user.EffectiveDisplayName()}

	h.mu.Lock()
	if active {
		if h.typingTimers[channelID] == nil {
			h.typingTimers[channelID] = make(map[string]*time.Timer)
			h.typingMeta[channelID] = make(map[string]TypingEntry)
		}
		_, alreadyTyping := h.typingMeta[channelID][user.ID]
		if existing := h.typingTimers[channelID][user.ID]; existing != nil {
			existing.Stop()
		}
		h.typingMeta[channelID][user.ID] = entry
		// Automatically expire typing indicator if client disconnects silently
		h.typingTimers[channelID][user.ID] = time.AfterFunc(4*time.Second, func() {
			h.SetTyping(channelID, user, false)
		})
		h.mu.Unlock()

		if !alreadyTyping {
			h.BroadcastEvent(topic, "typing.diff", map[string]any{
				"joins":  []TypingEntry{entry},
				"leaves": []TypingEntry{},
			})
		}
		return
	}

	// active == false
	var wasTyping bool
	if timers := h.typingTimers[channelID]; timers != nil {
		if t := timers[user.ID]; t != nil {
			t.Stop()
			delete(timers, user.ID)
		}
		if len(timers) == 0 {
			delete(h.typingTimers, channelID)
		}
	}
	if metas := h.typingMeta[channelID]; metas != nil {
		if _, ok := metas[user.ID]; ok {
			wasTyping = true
			delete(metas, user.ID)
		}
		if len(metas) == 0 {
			delete(h.typingMeta, channelID)
		}
	}
	h.mu.Unlock()

	if wasTyping {
		h.BroadcastEvent(topic, "typing.diff", map[string]any{
			"joins":  []TypingEntry{},
			"leaves": []TypingEntry{entry},
		})
	}
}

func (h *Hub) Unregister(c *Client) {
	c.mu.Lock()
	serverIDs := make([]string, 0, len(c.servers))
	for sid := range c.servers {
		serverIDs = append(serverIDs, sid)
	}
	channelIDs := make([]string, 0, len(c.channels))
	for cid := range c.channels {
		channelIDs = append(channelIDs, cid)
	}
	c.servers = map[string]struct{}{}
	c.channels = map[string]string{}
	c.mu.Unlock()

	for _, sid := range serverIDs {
		h.UnsubscribeServer(c, sid)
	}
	for _, cid := range channelIDs {
		h.UnsubscribeChannel(c, cid)
	}

	h.mu.Lock()
	if set := h.sessions[c.tokenHash]; set != nil {
		delete(set, c)
		if len(set) == 0 {
			delete(h.sessions, c.tokenHash)
		}
	}
	h.mu.Unlock()
}

// EvictUserFromServer removes a user's active server and channel subscriptions
// belonging to serverID and broadcasts presence leaves cleanly.
func (h *Hub) EvictUserFromServer(serverID, userID string) {
	serverTopic := "server:" + serverID

	h.mu.RLock()
	candidates := make(map[*Client]struct{})
	for c := range h.topics[serverTopic] {
		if c.user.ID == userID {
			candidates[c] = struct{}{}
		}
	}
	for _, set := range h.topics {
		for c := range set {
			if c.user.ID == userID {
				candidates[c] = struct{}{}
			}
		}
	}
	h.mu.RUnlock()

	for c := range candidates {
		c.mu.Lock()
		_, inServer := c.servers[serverID]
		delete(c.servers, serverID)

		var dropChannels []string
		for cid, sid := range c.channels {
			if sid == serverID {
				dropChannels = append(dropChannels, cid)
				delete(c.channels, cid)
			}
		}
		c.mu.Unlock()

		if inServer {
			h.UnsubscribeServer(c, serverID)
		}
		for _, cid := range dropChannels {
			h.UnsubscribeChannel(c, cid)
		}
	}
}

func (h *Hub) BroadcastEvent(topic, eventType string, data any) {
	payload, err := json.Marshal(map[string]any{
		"op":    "event",
		"topic": topic,
		"type":  eventType,
		"data":  data,
	})
	if err != nil {
		return
	}

	h.mu.RLock()
	targets := make([]*Client, 0, len(h.topics[topic]))
	for c := range h.topics[topic] {
		targets = append(targets, c)
	}
	h.mu.RUnlock()

	for _, c := range targets {
		c.trySend(payload)
	}
}
