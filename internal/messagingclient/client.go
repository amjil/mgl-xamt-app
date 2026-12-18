package messagingclient

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
)

type Client interface {
	CreateChannel(ctx context.Context, createdBy uuid.UUID, title string, memberIDs []uuid.UUID) (uuid.UUID, error)
	AddMembers(ctx context.Context, conversationID, actorID uuid.UUID, userIDs []uuid.UUID) error
	RemoveMember(ctx context.Context, conversationID, targetUserID, actorID uuid.UUID, reason string) error
	SendNotice(ctx context.Context, conversationID uuid.UUID, clientMessageID string, content map[string]any) error
}

type HTTPClient struct {
	baseURL        string
	serviceName    string
	serviceToken   string
	systemSenderID uuid.UUID
	httpClient     *http.Client
}

func NewHTTPClient(baseURL, serviceName, serviceToken string, systemSenderID uuid.UUID) *HTTPClient {
	return &HTTPClient{
		baseURL:        strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		serviceName:    strings.TrimSpace(serviceName),
		serviceToken:   strings.TrimSpace(serviceToken),
		systemSenderID: systemSenderID,
		httpClient:     &http.Client{Timeout: 5 * time.Second},
	}
}

func (c *HTTPClient) CreateChannel(ctx context.Context, createdBy uuid.UUID, title string, memberIDs []uuid.UUID) (uuid.UUID, error) {
	var resp struct {
		ConversationID uuid.UUID `json:"conversation_id"`
	}
	err := c.doJSON(ctx, http.MethodPost, "/internal/v1/conversations/channels", map[string]any{
		"created_by": createdBy,
		"title":      title,
		"member_ids": memberIDs,
	}, &resp)
	if err != nil {
		return uuid.Nil, err
	}
	return resp.ConversationID, nil
}

func (c *HTTPClient) AddMembers(ctx context.Context, conversationID, actorID uuid.UUID, userIDs []uuid.UUID) error {
	path := fmt.Sprintf("/internal/v1/conversations/%s/members", conversationID.String())
	return c.doJSON(ctx, http.MethodPost, path, map[string]any{
		"actor_id": actorID,
		"user_ids": userIDs,
	}, nil)
}

func (c *HTTPClient) RemoveMember(ctx context.Context, conversationID, targetUserID, actorID uuid.UUID, reason string) error {
	q := url.Values{}
	if actorID != uuid.Nil {
		q.Set("actor_id", actorID.String())
	}
	if reason != "" {
		q.Set("reason", reason)
	}
	path := fmt.Sprintf("/internal/v1/conversations/%s/members/%s", conversationID.String(), targetUserID.String())
	if qs := q.Encode(); qs != "" {
		path += "?" + qs
	}
	return c.doJSON(ctx, http.MethodDelete, path, nil, nil)
}

func (c *HTTPClient) SendNotice(ctx context.Context, conversationID uuid.UUID, clientMessageID string, content map[string]any) error {
	path := fmt.Sprintf("/internal/v1/conversations/%s/messages", conversationID.String())
	return c.doJSON(ctx, http.MethodPost, path, map[string]any{
		"sender_id":         c.systemSenderID,
		"client_message_id": clientMessageID,
		"message_type":      "notice",
		"content":           content,
	}, nil)
}

func (c *HTTPClient) doJSON(ctx context.Context, method, path string, body any, dst any) error {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(raw)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reader)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("X-Service-Name", c.serviceName)
	req.Header.Set("X-Service-Token", c.serviceToken)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("mgl-messaging %s %s: %w", method, path, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("mgl-messaging %s %s: status %d: %s", method, path, resp.StatusCode, strings.TrimSpace(string(msg)))
	}
	if dst != nil && resp.StatusCode != http.StatusNoContent {
		return json.NewDecoder(resp.Body).Decode(dst)
	}
	return nil
}
