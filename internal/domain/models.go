package domain

import (
	"encoding/json"
	"time"
)

type UserDTO struct {
	ID          string  `json:"id"`
	Username    string  `json:"username"`
	DisplayName string  `json:"display_name"`
	Avatar      *string `json:"avatar"`
	StatusEmoji *string `json:"status_emoji"`
	StatusText  *string `json:"status_text"`
	GlobalRole  string  `json:"global_role"`
	IsBot       bool    `json:"is_bot"`
}

func (u UserDTO) EffectiveDisplayName() string {
	if u.DisplayName != "" {
		return u.DisplayName
	}
	return u.Username
}

type ServerDTO struct {
	ID                string       `json:"id"`
	Name              string       `json:"name"`
	Slug              string       `json:"slug"`
	Description       *string      `json:"description"`
	Icon              *string      `json:"icon"`
	Visibility        string       `json:"visibility"`
	OwnerID           string       `json:"owner_id"`
	ViewerPermissions *int32       `json:"viewer_permissions"`
	InsertedAt        time.Time    `json:"inserted_at"`
	Channels          []ChannelDTO `json:"channels,omitempty"`
}

type ChannelDTO struct {
	ID        string `json:"id"`
	ServerID  string `json:"server_id"`
	Name      string `json:"name"`
	Slug      string `json:"slug"`
	Type      string `json:"type"`
	Position  int32  `json:"position"`
	HasUnread bool   `json:"has_unread"`
}

type ReplyToDTO struct {
	ID        string     `json:"id"`
	UserID    string     `json:"user_id"`
	Author    *UserDTO   `json:"author"`
	Excerpt   string     `json:"excerpt"`
	DeletedAt *time.Time `json:"deleted_at"`
}

type MessageDTO struct {
	ID               string              `json:"id"`
	ChannelID        string              `json:"channel_id"`
	UserID           string              `json:"user_id"`
	Author           *UserDTO            `json:"author"`
	ContentType      string              `json:"content_type"`
	ContentHTML      string              `json:"content_html"`
	PlainText        string              `json:"plain_text"`
	Content          json.RawMessage     `json:"content"`
	LinkPreview      json.RawMessage     `json:"link_preview"`
	ReplyToID        *string             `json:"reply_to_id"`
	ReplyTo          *ReplyToDTO         `json:"reply_to"`
	MentionedUserIDs []string            `json:"mentioned_user_ids"`
	IsPinned         bool                `json:"is_pinned"`
	DeletedAt        *time.Time          `json:"deleted_at"`
	InsertedAt       time.Time           `json:"inserted_at"`
	UpdatedAt        time.Time           `json:"updated_at"`
	IsBookmarkedByMe *bool               `json:"is_bookmarked_by_me,omitempty"`
	Reactions        map[string][]string `json:"reactions,omitempty"`
	Poll             json.RawMessage     `json:"poll,omitempty"`
}
