package dto

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type Body struct {
	ChatID       string `json:"chat_id"`
	ChatTitle    string `json:"chat_title"`
	IsGroup      bool   `json:"is_group"`
	SenderID     string `json:"sender_id"`
	SenderName   string `json:"sender_name"`
	SenderAvatar string `json:"sender_avatar"`
	ChatAvatar   string `json:"chat_avatar"`
	Text         string `json:"text"`
}

type NotifyEvent struct {
	Event   string          `json:"event"`
	UserIds []string        `json:"user_ids"`
	Body    json.RawMessage `json:"body"`
}

type PushToken struct {
	Token  string    `json:"token"`
	UserID uuid.UUID `json:"user_id"`
	At     time.Time `json:"at"`
}
