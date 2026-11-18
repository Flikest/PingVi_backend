package repository

import (
	"context"
	"errors"

	"github.com/Flikest/PingVi_backend/internal/delivery/dto"
	"github.com/bwmarrin/snowflake"
	"github.com/gocql/gocql"
)

func (r *RepositoryMessenger) InsertReaction(ctx context.Context, reaction dto.Reaction) error {
	insertReaction := r.Session.ContextQuery(
		ctx,
		`INSERT INTO messenger_keyspace.reactions
		 (chat_id, message_id, user_id, reaction, id, sended_at)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		[]string{":chat_id", ":message_id", ":user_id", ":reaction", ":id", ":sended_at"}).
		BindMap(map[string]interface{}{
			":chat_id":    reaction.ChatID,
			":message_id": reaction.MessageID,
			":user_id":    reaction.UserID,
			":reaction":   reaction.Reaction,
			":id":         reaction.ID,
			":sended_at":  reaction.SendedAt,
		})

	if err := insertReaction.ExecRelease(); err != nil {
		r.Log.Error("error with inserting reaction: ", "error", err)
		return err
	}
	return nil
}

func (r *RepositoryMessenger) SelectReactions(ctx context.Context, chatID gocql.UUID) ([]dto.Reaction, error) {
	query := r.Session.ContextQuery(
		ctx,
		`SELECT chat_id, message_id, user_id, reaction, id, sended_at
		 FROM messenger_keyspace.reactions
		 WHERE chat_id=?`,
		[]string{":chat_id"}).
		BindMap(map[string]interface{}{":chat_id": chatID})

	var reactions []dto.Reaction
	if err := query.SelectRelease(&reactions); err != nil {
		r.Log.Error("error with selecting all reactions from chat: ", "error", err)
		return nil, err
	}
	return reactions, nil
}

func (r *RepositoryMessenger) SelectReactionById(
	ctx context.Context,
	chatID gocql.UUID,
	messageID int64,
	userID gocql.UUID,
	reaction string,
) (dto.Reaction, error) {
	query := r.Session.ContextQuery(
		ctx,
		`SELECT chat_id, message_id, user_id, reaction, id, sended_at
		 FROM messenger_keyspace.reactions
		 WHERE chat_id=? AND message_id=? AND user_id=? AND reaction=?`,
		[]string{":chat_id", ":message_id", ":user_id", ":reaction"}).
		BindMap(map[string]interface{}{
			":chat_id":    chatID,
			":message_id": messageID,
			":user_id":    userID,
			":reaction":   reaction,
		})

	var res dto.Reaction
	if err := query.Scan(
		&res.ChatID,
		&res.MessageID,
		&res.UserID,
		&res.Reaction,
		&res.ID,
		&res.SendedAt,
	); err != nil {
		if errors.Is(err, gocql.ErrNotFound) {
			return dto.Reaction{}, gocql.ErrNotFound
		}
		r.Log.Error("error with selecting reaction by id: ", "error", err)
		return dto.Reaction{}, err
	}
	return res, nil
}

func (r *RepositoryMessenger) DeleteReaction(
	ctx context.Context,
	chatID gocql.UUID,
	messageID snowflake.ID,
	userID gocql.UUID,
	reaction string,
) error {
	query := r.Session.ContextQuery(
		ctx,
		`DELETE FROM messenger_keyspace.reactions
		 WHERE chat_id=? AND message_id=? AND user_id=? AND reaction=?`,
		[]string{":chat_id", ":message_id", ":user_id", ":reaction"}).
		BindMap(map[string]interface{}{
			":chat_id":    chatID,
			":message_id": messageID,
			":user_id":    userID,
			":reaction":   reaction,
		})

	if err := query.ExecRelease(); err != nil {
		r.Log.Error("error with deleting reaction: ", "error", err)
		return err
	}
	return nil
}
