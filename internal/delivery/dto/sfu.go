package dto

import "github.com/google/uuid"

type CreateJoinToken struct {
	TopicID uuid.UUID `json:"topic_id"`
	Name    string    `json:"name"`
}
