package dto

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type Coordinate struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

type ChartDrawing struct {
	ID          uuid.UUID       `json:"id" db:"id"`
	UserID      uuid.UUID       `json:"user_id" db:"user_id"`
	Symbol      string          `json:"symbol" db:"symbol"`
	Timeframe   string          `json:"timeframe" db:"timeframe"`
	Type        string          `json:"type" db:"type"`
	Coordinates []Coordinate    `json:"coordinates" db:"coordinates"`
	Payload     json.RawMessage `json:"payload,omitempty" db:"payload"`
	ZIndex      int             `json:"z_index" db:"z_index"`
	CreatedAt   time.Time       `json:"created_at" db:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at" db:"updated_at"`
}
