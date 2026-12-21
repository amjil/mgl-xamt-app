package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
)

type Target struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

type DispatchRequest struct {
	NotificationType string         `json:"notification_type"`
	RecipientUserIDs []uuid.UUID    `json:"recipient_user_ids"`
	ScopeKey         string         `json:"scope_key,omitempty"`
	ActorID          *uuid.UUID     `json:"actor_id,omitempty"`
	Target           *Target        `json:"target,omitempty"`
	Title            string         `json:"title"`
	Body             string         `json:"body,omitempty"`
	DeepLink         string         `json:"deep_link,omitempty"`
	Metadata         map[string]any `json:"metadata,omitempty"`
	DedupKey         string         `json:"dedup_key,omitempty"`
	Priority         string         `json:"priority,omitempty"`
}

type Client struct {
	baseURL      string
	serviceName  string
	serviceToken string
	httpClient   *http.Client
}

func NewClient(baseURL, serviceName, serviceToken string) *Client {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" || strings.TrimSpace(serviceToken) == "" {
		return nil
	}
	if strings.TrimSpace(serviceName) == "" {
		serviceName = "xamt"
	}
	return &Client{
		baseURL:      baseURL,
		serviceName:  serviceName,
		serviceToken: serviceToken,
		httpClient:   &http.Client{Timeout: 3 * time.Second},
	}
}

func (c *Client) Dispatch(ctx context.Context, req DispatchRequest) error {
	if c == nil || len(req.RecipientUserIDs) == 0 {
		return nil
	}
	raw, err := json.Marshal(req)
	if err != nil {
		return err
	}

	httpReq, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		c.baseURL+"/internal/v1/notifications",
		bytes.NewReader(raw),
	)
	if err != nil {
		return err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("X-Service-Name", c.serviceName)
	httpReq.Header.Set("X-Service-Token", c.serviceToken)

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		return fmt.Errorf("mgl-notification returned status %d", resp.StatusCode)
	}
	return nil
}
