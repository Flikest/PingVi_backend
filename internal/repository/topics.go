package repository

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/Flikest/PingVi_backend/internal/delivery/dto"
	"github.com/gocql/gocql"
)

func (r *RepositoryMessenger) InsertTopicByID(ctx context.Context, topicID, channelID gocql.UUID) error {
	insert := r.Session.ContextQuery(
		ctx,
		`INSERT INTO messenger_keyspace.topics_by_id (id, channel_id) VALUES (?,?)`,
		[]string{":id", ":channel_id"}).
		BindMap(map[string]interface{}{
			":id":         topicID,
			":channel_id": channelID,
		})

	return insert.ExecRelease()
}

func (r *RepositoryMessenger) InsertTopic(ctx context.Context, topic dto.Topic) error {
	insert := r.Session.ContextQuery(
		ctx,
		`INSERT INTO messenger_keyspace.topics
		 (channel_id, id, directory_id, name, topic_type, position, is_private, created_at, updated_at)
		 VALUES (?,?,?,?,?,?,?,?,?)`,
		[]string{
			":channel_id", ":id", ":directory_id", ":name", ":topic_type",
			":position", ":is_private", ":created_at", ":updated_at",
		}).
		BindMap(map[string]interface{}{
			":channel_id":   topic.ChannelId,
			":id":           topic.ID,
			":directory_id": topic.DirectoryID,
			":name":         topic.Name,
			":topic_type":   topic.TopicType,
			":position":     topic.Position,
			":is_private":   topic.IsPrivate,
			":created_at":   topic.CreatedAt,
			":updated_at":   topic.UpdatedAt,
		})

	return insert.ExecRelease()
}

func (r *RepositoryMessenger) SelectGeneralTextTopicID(ctx context.Context, channelID gocql.UUID) (gocql.UUID, error) {
	query := r.Session.ContextQuery(
		ctx,
		`SELECT id, name, topic_type 
		 FROM messenger_keyspace.topics 
		 WHERE channel_id = ?`,
		[]string{":channel_id"},
	).BindMap(map[string]interface{}{
		":channel_id": channelID,
	})

	defer query.Release()

	var topics []dto.Topic
	if err := query.SelectRelease(&topics); err != nil {
		return gocql.UUID{}, err
	}

	for _, t := range topics {
		if strings.EqualFold(t.Name, "general") && t.TopicType == "text" {
			return t.ID, nil
		}
	}

	return gocql.UUID{}, gocql.ErrNotFound
}

func (r *RepositoryMessenger) CreateTopic(ctx context.Context, topic dto.CreateTopic) (dto.Topic, error) {
	permission, err := r.SelectPermissions(ctx, topic.UserID, topic.ChannelId)
	if err != nil {
		r.Log.Error("error with selecting user permission from channel: ", "error", err)
		return dto.Topic{}, err
	}

	if permission[5] != '1' {
		r.Log.Warn("the user does not have enough rights")
		return dto.Topic{}, errors.New("the user does not have enough rights")
	}

	topicID, err := gocql.RandomUUID()
	if err != nil {
		r.Log.Error("error with generating topic id: ", "error", err)
		return dto.Topic{}, err
	}

	now := time.Now()

	createTopic := r.Session.ContextQuery(
		ctx,
		`
		INSERT INTO messenger_keyspace.topics
		(channel_id, id, directory_id, name, topic_type, position, is_private, created_at, updated_at)
		VALUES (?,?,?,?,?,?,?,?,?)
		`,
		[]string{
			":channel_id", ":id", ":directory_id", ":name", ":topic_type",
			":position", ":is_private", ":created_at", ":updated_at",
		}).
		BindMap(map[string]interface{}{
			":channel_id":   topic.ChannelId,
			":id":           topicID,
			":directory_id": topic.DirectoryID,
			":name":         topic.Name,
			":topic_type":   topic.TopicType,
			":position":     topic.Position,
			":is_private":   topic.IsPrivate,
			":created_at":   now,
			":updated_at":   now,
		})

	if err := createTopic.ExecRelease(); err != nil {
		r.Log.Error("error with inserting topic: ", "error", err)
		return dto.Topic{}, err
	}

	if err := r.InsertTopicByID(ctx, topicID, topic.ChannelId); err != nil {
		r.Log.Error("error with inserting topic_by_id: ", "error", err)
		return dto.Topic{}, err
	}

	return dto.Topic{
		ID:          topicID,
		ChannelId:   topic.ChannelId,
		DirectoryID: topic.DirectoryID,
		Name:        topic.Name,
		TopicType:   topic.TopicType,
		Position:    topic.Position,
		IsPrivate:   topic.IsPrivate,
		CreatedAt:   now,
	}, nil
}

func (r *RepositoryMessenger) SelectTopicsFromChannel(ctx context.Context, channelID gocql.UUID) ([]dto.Topic, error) {
	selectTopic := r.Session.ContextQuery(
		ctx,
		`SELECT channel_id, id, directory_id, name, topic_type, position, is_private, created_at, updated_at
		 FROM messenger_keyspace.topics
		 WHERE channel_id=?`,
		[]string{":channel_id"}).
		BindMap(map[string]interface{}{
			":channel_id": channelID,
		})

	var topics []dto.Topic
	if err := selectTopic.SelectRelease(&topics); err != nil {
		r.Log.Error("error with selecting topics from channel: ", "error", err)
		return nil, err
	}
	return topics, nil
}

func (r *RepositoryMessenger) UpdateTopic(ctx context.Context, topic dto.UpdateTopic) (dto.Topic, error) {
	now := time.Now()

	permission, err := r.SelectPermissions(ctx, topic.UserID, topic.ChannelId)
	if err != nil {
		r.Log.Error("error with selecting user permission from channel: ", "error", err)
		return dto.Topic{}, err
	}

	if permission[5] != '1' {
		return dto.Topic{}, errors.New("the user does not have enough rights")
	}

	updateTopic := r.Session.ContextQuery(
		ctx,
		`
		UPDATE messenger_keyspace.topics
		SET name=?, topic_type=?, position=?, is_private=?, updated_at=?
		WHERE channel_id=? AND id=?
		`,
		[]string{
			":name", ":topic_type", ":position", ":is_private", ":updated_at",
			":channel_id", ":id",
		}).
		BindMap(map[string]interface{}{
			":name":       topic.Name,
			":topic_type": topic.TopicType,
			":position":   topic.Position,
			":is_private": topic.IsPrivate,
			":updated_at": now,
			":channel_id": topic.ChannelId,
			":id":         topic.ID,
		})

	if err := updateTopic.ExecRelease(); err != nil {
		r.Log.Error("error with updating topic: ", "error", err)
		return dto.Topic{}, err
	}

	return dto.Topic{
		ID:        topic.ID,
		ChannelId: topic.ChannelId,
		Name:      topic.Name,
		TopicType: topic.TopicType,
		Position:  topic.Position,
		IsPrivate: topic.IsPrivate,
		UpdatedAt: now,
	}, nil
}

func (r *RepositoryMessenger) SelectTopicsByChannelID(
	ctx context.Context, channelID gocql.UUID,
) ([]dto.Topic, error) {
	selectTopics := r.Session.ContextQuery(
		ctx,
		`SELECT channel_id, id, directory_id, name, topic_type, position, is_private, created_at, updated_at
		 FROM messenger_keyspace.topics WHERE channel_id=?`,
		[]string{":channel_id"}).
		BindMap(map[string]interface{}{":channel_id": channelID})

	var topics []dto.Topic
	if err := selectTopics.SelectRelease(&topics); err != nil {
		r.Log.Error("error with selecting topics from channel: ", "error", err)
		return nil, err
	}
	return topics, nil
}

func (r *RepositoryMessenger) SelectChannelIDByTopicID(ctx context.Context, topicID gocql.UUID) (gocql.UUID, error) {
	query := r.Session.ContextQuery(
		ctx,
		`SELECT channel_id FROM messenger_keyspace.topics_by_id WHERE id=?`,
		[]string{":id"}).
		BindMap(map[string]interface{}{
			":id": topicID,
		})

	var channelID gocql.UUID
	if err := query.Scan(&channelID); err != nil {
		return gocql.UUID{}, err
	}
	return channelID, nil
}

func (r *RepositoryMessenger) SelectTopicName(ctx context.Context, topicID, channelID gocql.UUID) (string, error) {
	query := r.Session.ContextQuery(
		ctx,
		`SELECT name FROM messenger_keyspace.topics WHERE channel_id=? AND id=?`,
		[]string{":channel_id", ":id"}).
		BindMap(map[string]interface{}{
			":channel_id": channelID,
			":id":         topicID,
		})

	var name string
	if err := query.Scan(&name); err != nil {
		r.Log.Error("error with selecting topic name by id and channel id: ", "error", err)
		return "", err
	}
	return name, nil
}

func (r *RepositoryMessenger) DeleteTopic(ctx context.Context, channelID, topicID gocql.UUID) error {
	deleteTopic := r.Session.ContextQuery(
		ctx,
		`DELETE FROM messenger_keyspace.topics WHERE channel_id=? AND id=?`,
		[]string{":channel_id", ":id"}).
		BindMap(map[string]interface{}{
			":channel_id": channelID,
			":id":         topicID,
		})
	if err := deleteTopic.ExecRelease(); err != nil {
		return err
	}

	deleteByID := r.Session.ContextQuery(
		ctx,
		`DELETE FROM messenger_keyspace.topics_by_id WHERE id=?`,
		[]string{":id"}).
		BindMap(map[string]interface{}{
			":id": topicID,
		})
	return deleteByID.ExecRelease()
}

func (r *RepositoryMessenger) DeleteChannelTopicsByChannelID(ctx context.Context, channelID gocql.UUID) error {
	topics, err := r.SelectTopicsByChannelID(ctx, channelID)
	if err != nil {
		return err
	}
	for _, t := range topics {
		if err := r.DeleteTopic(ctx, channelID, t.ID); err != nil {
			r.Log.Warn("error deleting topic", "error", err, "topicID", t.ID)
		}
	}
	return nil
}

func (r *RepositoryMessenger) BackfillTopicsByID(ctx context.Context) error {
	iter := r.Session.Query(
		`SELECT channel_id, id FROM messenger_keyspace.topics`,
		[]string{},
	).WithContext(ctx).Iter()

	var channelID, topicID gocql.UUID
	for iter.Scan(&channelID, &topicID) {
		if err := r.InsertTopicByID(ctx, topicID, channelID); err != nil {
			r.Log.Warn("backfill topics_by_id failed", "error", err, "topicID", topicID)
		}
	}
	if err := iter.Close(); err != nil {
		r.Log.Error("error closing iterator: ", "error", err)
		return err
	}
	return nil
}
