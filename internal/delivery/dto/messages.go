package dto

import (
	"time"

	"github.com/bwmarrin/snowflake"
	"github.com/gocql/gocql"
)

type Block struct {
	Type    string `json:"type"`
	Message string `json:"message"`
}

type Message struct {
	ID        snowflake.ID `db:"id"          json:"id"`
	ChannelID gocql.UUID   `json:"channel_id"`
	ChatID    gocql.UUID   `db:"chat_id"     json:"chat_id"`
	SenderID  gocql.UUID   `db:"sender_id"   json:"sender_id"`
	Message   string       `db:"message"     json:"message"`
	BacketID  int64        `db:"backet_id"   json:"-"`
	IsMy      bool         `db:"-"           json:"is_my"`
	IsSystem  bool         `db:"-"           json:"is_system"`
	ReplyToID snowflake.ID `db:"reply_to_id" json:"reply_to_id"`
	CreatedAt time.Time    `db:"created_at"  json:"created_at"`
	UpdatedAt *time.Time   `db:"updated_at" json:"updated_at,omitempty"`
	ClientID  string       `json:"client_id,omitempty"`
}

type MessageFromClient struct {
	ID        snowflake.ID `json:"id"`
	ChatID    gocql.UUID   `json:"chat_id"`
	Message   string       `json:"message"`
	ReplyToID snowflake.ID `json:"reply_to_id"`
	CreatedAt time.Time    `json:"created_at"`
	UpdatedAt time.Time    `json:"updated_at"`
}

type LinkPreviewResponse struct {
	Type    string `json:"type"`
	Message string `json:"message"`
}

type ReadMessage struct {
	ChatID    gocql.UUID   `json:"chat_id"`
	UserID    gocql.UUID   `json:"user_id"`
	MessageID snowflake.ID `json:"message_id"`
	At        time.Time    `json:"at"`
}

type MessagesPage struct {
	Messages []Message `json:"messages"`
	HasMore  bool      `json:"has_more"`
}

type AddMessage struct {
	ChannelID gocql.UUID   `json:"channel_id"`
	ChatID    gocql.UUID   `json:"chat_id"`
	SenderID  gocql.UUID   `json:"sender_id"`
	ReplyToID snowflake.ID `json:"reply_to_id"`
	Message   string       `json:"message"`
	IsSystem  bool         `json:"is_system"`
	IsMy      bool         `json:"is_my"`
	ClientID  string       `json:"client_id"`
}

type LeaveMemberMessage struct {
	ChatID  gocql.UUID `json:"chat_id"`
	Message string     `json:"message"`
}

type KickMemberMessage struct {
	UserID  gocql.UUID `json:"user_id"`
	ChatID  gocql.UUID `json:"chat_id"`
	Message string     `json:"message"`
}

type UpdateMessage struct {
	ID        snowflake.ID `json:"id"`
	UserID    gocql.UUID   `json:"user_id"`
	ChatID    gocql.UUID   `json:"chat_id"`
	SenderID  gocql.UUID   `json:"sender_id"`
	Message   string       `json:"message"`
	ReplyToID snowflake.ID `json:"reply_to_id"`
	CreatedAt time.Time    `json:"created_at"`
}

type ClearMessage struct {
	CommunityType string     `json:"community_type"`
	CommunityID   gocql.UUID `json:"chat_id"`
	UserID        gocql.UUID `json:"user_id"`
}

type DeleteMessage struct {
	ID       snowflake.ID `json:"id"`
	ChatID   gocql.UUID   `json:"chat_id"`
	SenderID gocql.UUID   `json:"sender_id"`
}

type DeleteChatMessage struct {
	ChatID gocql.UUID `json:"chat_id"`
}
