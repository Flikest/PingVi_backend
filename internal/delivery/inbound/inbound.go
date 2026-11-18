package inbound

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/bwmarrin/snowflake"
	"github.com/gocql/gocql"
)

type InboundMessage struct {
	Operation string          `json:"Operation"`
	Message   InboundMsgBody  `json:"Message"`
	Reaction  json.RawMessage `json:"Reaction"` // не парсим — клиент шлёт мусор
	Status    string          `json:"Status"`
	Statuses  json.RawMessage `json:"Statuses"` // объект вместо массива — не парсим
}

type InboundMsgBody struct {
	ID        string          `json:"id"`
	ChatID    string          `json:"chat_id"`
	SenderID  string          `json:"sender_id"`
	Message   string          `json:"message"`
	BacketID  string          `json:"backet_id"`
	IsMy      bool            `json:"is_my"`
	IsSystem  bool            `json:"is_system"`
	ReplyToID string          `json:"reply_to_id"`
	CreatedAt json.RawMessage `json:"created_at"` // unix millis в строке — не парсим в time.Time
	UpdatedAt json.RawMessage `json:"updated_at"`
}

// Хелперы для парсинга строковых UUID/snowflake/времени.
// Все возвращают zero-value на пустой строке — не падают.

func ParseUUID(s string) gocql.UUID {
	if s == "" {
		return gocql.UUID{}
	}
	u, err := gocql.ParseUUID(s)
	if err != nil {
		return gocql.UUID{}
	}
	return u
}

func ParseSnowflake(s string) snowflake.ID {
	if s == "" {
		return 0
	}
	id, err := snowflake.ParseString(s)
	if err != nil {
		return 0
	}
	return id
}

func ParseTime(s json.RawMessage) time.Time {
	if len(s) == 0 {
		return time.Time{}
	}
	raw := strings.Trim(string(s), `"`)
	if raw == "" || raw == "null" {
		return time.Time{}
	}
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t
	}
	if ms, err := strconv.ParseInt(raw, 10, 64); err == nil {
		return time.UnixMilli(ms)
	}
	return time.Time{}
}
