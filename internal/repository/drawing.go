package repository

import (
	"context"
	"fmt"

	"github.com/Flikest/PingVi_backend/internal/delivery/dto"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (r *RepositoryDrawing) GetDrawings(ctx context.Context, userID uuid.UUID, symbol, timeframe string) ([]dto.ChartDrawing, error) {
	query := `
		SELECT id, user_id, symbol, timeframe, type, coordinates, payload, z_index, created_at, updated_at
		FROM chart_drawings
		WHERE user_id = $1 AND symbol = $2 AND timeframe = $3
		ORDER BY z_index ASC, created_at ASC
	`

	rows, err := r.DB.Query(ctx, query, userID, symbol, timeframe)
	if err != nil {
		return nil, fmt.Errorf("query drawings: %w", err)
	}
	defer rows.Close()

	drawings, err := pgx.CollectRows(rows, pgx.RowToStructByName[dto.ChartDrawing])
	if err != nil {
		return nil, fmt.Errorf("collect drawings: %w", err)
	}

	if drawings == nil {
		drawings = []dto.ChartDrawing{}
	}

	return drawings, nil
}

func (r *RepositoryDrawing) UpsertDrawings(ctx context.Context, drawings []dto.ChartDrawing) error {
	if len(drawings) == 0 {
		return nil
	}

	query := `
		INSERT INTO chart_drawings (id, user_id, symbol, timeframe, type, coordinates, payload, z_index)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (id) DO UPDATE SET
			coordinates = EXCLUDED.coordinates,
			payload     = EXCLUDED.payload,
			z_index     = EXCLUDED.z_index,
			updated_at  = NOW()
		-- Защита: обновляем запись только если она принадлежит тому же пользователю
		WHERE chart_drawings.user_id = EXCLUDED.user_id
	`

	batch := &pgx.Batch{}
	for _, d := range drawings {
		if d.ID == uuid.Nil {
			d.ID = uuid.New()
		}

		var payload any = d.Payload
		if len(d.Payload) == 0 {
			payload = nil
		}

		batch.Queue(
			query,
			d.ID,
			d.UserID,
			d.Symbol,
			d.Timeframe,
			d.Type,
			d.Coordinates,
			payload,
			d.ZIndex,
		)
	}

	br := r.DB.SendBatch(ctx, batch)
	defer br.Close()

	for i := 0; i < len(drawings); i++ {
		if _, err := br.Exec(); err != nil {
			return fmt.Errorf("batch upsert item %d: %w", i, err)
		}
	}

	return nil
}

func (r *RepositoryDrawing) DeleteDrawing(ctx context.Context, userID, drawingID uuid.UUID) error {
	query := `
		DELETE FROM chart_drawings
		WHERE id = $1 AND user_id = $2
	`

	cmdTag, err := r.DB.Exec(ctx, query, drawingID, userID)
	if err != nil {
		return fmt.Errorf("delete drawing: %w", err)
	}

	if cmdTag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}

	return nil
}

func (r *RepositoryDrawing) ClearChartDrawings(ctx context.Context, userID uuid.UUID, symbol, timeframe string) error {
	query := `
		DELETE FROM chart_drawings
		WHERE user_id = $1 AND symbol = $2 AND timeframe = $3
	`

	_, err := r.DB.Exec(ctx, query, userID, symbol, timeframe)
	if err != nil {
		return fmt.Errorf("clear chart drawings: %w", err)
	}

	return nil
}
