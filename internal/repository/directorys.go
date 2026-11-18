package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/Flikest/PingVi_backend/internal/delivery/dto"
	"github.com/gocql/gocql"
	"github.com/google/uuid"
)

func (r *RepositoryMessenger) CreateDirectory(ctx context.Context, dir dto.CreateDirectory) (dto.Directory, error) {
	now := time.Now()

	dirID, err := gocql.RandomUUID()
	if err != nil {
		r.Log.Error("error with generate dir id: ", "error", err)
		return dto.Directory{}, err
	}

	createDirectory := r.Session.ContextQuery(
		ctx,
		`
		INSERT INTO messenger_keyspace.directory (channel_id, id, name, created_at)
		VALUES (?, ?, ?, ?)
		`, []string{":channel_id", ":id", ":name", ":created_at"}).
		BindMap(map[string]interface{}{
			":channel_id": dir.ChannelID,
			":id":         dirID,
			":name":       dir.Name,
			":created_at": now,
		})

	if err := createDirectory.ExecRelease(); err != nil {
		r.Log.Error("error when create directory: ", "error", err)
		return dto.Directory{}, err
	}

	return dto.Directory{
		ID:        dirID,
		ChannelID: dir.ChannelID,
		Name:      dir.Name,
		CreatedAt: now,
	}, nil
}

func (r *RepositoryMessenger) SelectDirectoryName(ctx context.Context, channelID, directoryID uuid.UUID) (string, error) {
	selectDirectoryName := r.Session.ContextQuery(
		ctx,
		`
		SELECT name FROM messenger_keyspace.directory
		WHERE id = :id AND channel_id = :channel_id
	`, []string{":id", ":channel_id"}).
		BindMap(map[string]interface{}{
			":id":         directoryID,
			":channel_id": channelID,
		})

	var name string
	if err := selectDirectoryName.Scan(&name); err != nil {
		if err == gocql.ErrNotFound {
			return "", fmt.Errorf("directory %s not found for channel %s", directoryID, channelID)
		}
		r.Log.Error("error when select directory name: ", "error", err)
		return "", err
	}

	return name, nil
}

func (r *RepositoryMessenger) SelectAllDirectorys(ctx context.Context, channel_id gocql.UUID) ([]dto.Directory, error) {
	selectDirectorys := r.Session.ContextQuery(
		ctx,
		`SELECT * FROM messenger_keyspace.directory WHERE channel_id=?`,
		[]string{":channel_id"}).BindMap(map[string]interface{}{
		":channel_id": channel_id,
	})

	var directorys []dto.Directory
	if err := selectDirectorys.SelectRelease(&directorys); err != nil {
		r.Log.Error("error when select all directorys: ", "error", err)
		return nil, err
	}

	return directorys, nil
}

func (r *RepositoryMessenger) UpdateDirectory(ctx context.Context, dir dto.UpdateDirectory) (dto.Directory, error) {
	now := time.Now()

	updateDirectory := r.Session.ContextQuery(
		ctx,
		`
		UPDATE FROM messenger_keyspace.directory
		SET name=?, updated_at=? 
		WHERE channel_id=? AND id=?
		`,
		[]string{":name", ":updated_at", ":channel_id", ":id"},
	).BindMap(
		map[string]interface{}{
			":name":       dir.Name,
			":updated_at": now,
			":channel_id": dir.ChannelID,
			":id":         dir.ID,
		},
	)

	if err := updateDirectory.ExecRelease(); err != nil {
		r.Log.Error("error when update directory: ", "error", err)
		return dto.Directory{}, err
	}

	return dto.Directory{
		ID:        dir.ID,
		ChannelID: dir.ChannelID,
		Name:      dir.Name,
		UpdatedAt: now,
	}, nil
}

func (r *RepositoryMessenger) DeleteDirectory(ctx context.Context, dirID, channelID gocql.UUID) error {
	deleteDirectory := r.Session.ContextQuery(
		ctx,
		`DELETE FROM messenger_keyspace.directory WHERE channel_id=? AND id=?`,
		[]string{":channel_id", ":id"}).
		BindMap(map[string]interface{}{
			":channel_id": channelID,
			":id":         dirID,
		})

	if err := deleteDirectory.ExecRelease(); err != nil {
		r.Log.Error("error when delete directory: ", "error", err)
		return err
	}

	return nil
}
