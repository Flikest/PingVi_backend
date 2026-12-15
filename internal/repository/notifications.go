package repository

import (
	"context"

	"github.com/Flikest/PingVi_backend/internal/delivery/dto"
	"github.com/google/uuid"
)

func (r *RepositoryNotifications) UpsertToken(ctx context.Context, pt dto.PushToken) error {
	query := `
		INSERT INTO tokens (token, user_id, at)
		VALUES ($1, $2, $3)
		ON CONFLICT (token) DO UPDATE 
		SET user_id = EXCLUDED.user_id,
		    at = EXCLUDED.at
	`

	_, err := r.DB.Exec(ctx, query, pt.Token, pt.UserID, pt.At)
	if err != nil {
		r.Log.Error("error upserting user push token", "error", err)
		return err
	}

	return nil
}

func (r *RepositoryNotifications) GetTokens(ctx context.Context, userID uuid.UUID) ([]dto.PushToken, error) {
	query := "SELECT token, user_id, at FROM tokens WHERE user_id = $1"

	rows, err := r.DB.Query(ctx, query, userID)
	if err != nil {
		r.Log.Error("error with selecting user tokens: ", "error", err)
		return nil, err
	}
	defer rows.Close()

	var tokens []dto.PushToken

	for rows.Next() {
		var token dto.PushToken

		if err := rows.Scan(
			&token.Token,
			&token.UserID,
			&token.At,
		); err != nil {
			r.Log.Error("error with scanning tokens: ", "error", err)
			return nil, err
		}

		tokens = append(tokens, token)
	}

	if err := rows.Err(); err != nil {
		r.Log.Error("error iterating token rows: ", "error", err)
		return nil, err
	}

	return tokens, nil
}

func (r *RepositoryNotifications) DeleteToken(ctx context.Context, token string) error {
	query := "DELETE FROM tokens WHERE token = $1"

	_, err := r.DB.Exec(ctx, query, token)
	if err != nil {
		r.Log.Error("error deleting push token", "error", err)
		return err
	}

	return nil
}
