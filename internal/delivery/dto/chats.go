package dto

import (
	"time"

	"github.com/gocql/gocql"
)

type SearchedCommunity struct {
	ID          gocql.UUID `db:"community_id" json:"id"`
	Type        string     `db:"community_type" json:"type"`
	Name        string     `db:"name" json:"name"`
	Description string     `db:"description" json:"description"`
	AvatarURLs  []string   `db:"avatar_urls" json:"avatar_urls"`
	OwnerID     gocql.UUID `db:"owner_id" json:"owner_id"`
	CreatedAt   time.Time  `db:"created_at" json:"created_at"`
}

type SearchedUserDB struct {
	ID            string   `db:"id"`
	Name          string   `db:"name"`
	Avatar        []string `db:"avatar"`
	ProfileStatus *string  `db:"profile_status"`
}

type SearchedUserItem struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Avatar string `json:"avatar"`
}
