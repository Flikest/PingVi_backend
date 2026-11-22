package repository

import (
	"context"
	"errors"

	"github.com/Flikest/PingVi_backend/internal/delivery/dto"
	"github.com/bwmarrin/snowflake"
	"github.com/gocql/gocql"
)

const defaultPageSize = 50

type MessageCursor struct {
	CursorID  int64
	Direction string
	Limit     int
}

func (r *RepositoryMessenger) SelectUnreadCountMessage(
	ctx context.Context, userID, chatID gocql.UUID,
) (int64, error) {
	var lastReadID int64
	readQuery := r.Session.ContextQuery(
		ctx,
		`SELECT last_read_message_id FROM messenger_keyspace.user_read_positions
		 WHERE user_id=? AND chat_id=?`,
		[]string{":user_id", ":chat_id"}).
		BindMap(map[string]interface{}{
			":user_id": userID,
			":chat_id": chatID,
		})

	if err := readQuery.Scan(&lastReadID); err != nil {
		if !errors.Is(err, gocql.ErrNotFound) {
			r.Log.Warn("failed to read last_read_message_id, counting all as unread",
				"error", err, "user_id", userID, "chat_id", chatID)
		}
		lastReadID = 0
	}

	var counts []int64
	countQuery := r.Session.ContextQuery(
		ctx,
		`SELECT COUNT(*) FROM messenger_keyspace.messages
		 WHERE chat_id=? AND id>?`,
		[]string{":chat_id", ":last_read_id"}).
		BindMap(map[string]interface{}{
			":chat_id":      chatID,
			":last_read_id": lastReadID,
		})

	if err := countQuery.SelectRelease(&counts); err != nil {
		r.Log.Error("error counting unread messages: ", "error", err)
		return 0, err
	}
	if len(counts) == 0 {
		return 0, nil
	}
	return counts[0], nil
}

func (r *RepositoryMessenger) SelectLastMessageByChatID(
	ctx context.Context, chatID gocql.UUID,
) (*dto.Message, error) {
	var messages []dto.Message
	msgQuery := r.Session.ContextQuery(
		ctx,
		`SELECT id, chat_id, sender_id, message, reply_to_id, created_at, updated_at
		 FROM messenger_keyspace.messages
		 WHERE chat_id=?
		 ORDER BY id DESC LIMIT 1`,
		[]string{":chat_id"}).
		BindMap(map[string]interface{}{":chat_id": chatID})

	if err := msgQuery.SelectRelease(&messages); err != nil {
		r.Log.Error("error getting last message: ", "error", err)
		return nil, err
	}
	if len(messages) == 0 {
		return nil, nil
	}
	return &messages[0], nil
}

func (r *RepositoryMessenger) DeleteMessagesByChatID(ctx context.Context, chatID gocql.UUID) error {
	if err := r.Session.ContextQuery(
		ctx,
		`DELETE FROM messenger_keyspace.messages WHERE chat_id=?`,
		[]string{":chat_id"}).
		BindMap(map[string]interface{}{":chat_id": chatID}).
		ExecRelease(); err != nil {
		r.Log.Error("error with deleting messages: ", "error", err)
		return err
	}
	return nil
}

func (r *RepositoryMessenger) ReadMessage(ctx context.Context, rm dto.ReadMessage) error {
	readMessage := r.Session.ContextQuery(
		ctx,
		`INSERT INTO messenger_keyspace.user_read_positions
		 (user_id, chat_id, last_read_message_id, last_read_time)
		 VALUES (?,?,?,?)`,
		[]string{
			":user_id", ":chat_id", ":last_read_message_id", ":last_read_time",
		}).
		BindMap(map[string]interface{}{
			":user_id":              rm.UserID,
			":chat_id":              rm.ChatID,
			":last_read_message_id": int64(rm.MessageID),
			":last_read_time":       rm.At,
		})

	if err := readMessage.ExecRelease(); err != nil {
		r.Log.Error("error with inserting last read message: ", "error", err)
		return err
	}
	return nil
}

func (r *RepositoryMessenger) SelectLastMessageByTopicIDs(ctx context.Context, topicIDs []gocql.UUID) (*dto.Message, error) {
	if len(topicIDs) == 0 {
		return nil, nil
	}

	var best *dto.Message
	for _, topicID := range topicIDs {
		msg, err := r.SelectLastMessageByChatID(ctx, topicID)
		if err != nil {
			r.Log.Error("error with selecting last message by topic id: ", "error", err, "topicID", topicID)
			return nil, err
		}
		if msg == nil {
			continue
		}
		if best == nil || msg.CreatedAt.After(best.CreatedAt) {
			best = msg
		}
	}
	return best, nil
}

func (r *RepositoryMessenger) SelectUnreadCountByTopicIDs(ctx context.Context, userID gocql.UUID, topicIDs []gocql.UUID) (int64, error) {
	var total int64
	for _, topicID := range topicIDs {
		n, err := r.SelectUnreadCountMessage(ctx, userID, topicID)
		if err != nil {
			r.Log.Error("error with selecting unread count by topic id: ", "error", err, "topicID", topicID)
			return 0, err
		}
		total += n
	}
	return total, nil
}

func (r *RepositoryMessenger) InsertMessage(ctx context.Context, message dto.Message) error {
	addMessage := r.Session.ContextQuery(
		ctx,
		`INSERT INTO messenger_keyspace.messages
		 (id, chat_id, sender_id, message, reply_to_id, created_at)
		 VALUES (?,?,?,?,?,?)`,
		[]string{
			":id", ":chat_id", ":sender_id",
			":message", ":reply_to_id", ":created_at",
		}).
		BindMap(map[string]interface{}{
			":id":          int64(message.ID),
			":chat_id":     message.ChatID,
			":sender_id":   message.SenderID,
			":message":     message.Message,
			":reply_to_id": message.ReplyToID,
			":created_at":  message.CreatedAt,
		})

	if err := addMessage.ExecRelease(); err != nil {
		r.Log.Error("error with inserting message: ", "error", err)
		return err
	}
	return nil
}

func (r *RepositoryMessenger) SelectMessagesByChatID(
	ctx context.Context, chatID, userID gocql.UUID, cursor MessageCursor,
) ([]dto.Message, error) {
	limit := cursor.Limit
	if limit <= 0 {
		limit = defaultPageSize
	}

	var messages []dto.Message

	switch cursor.Direction {
	case "newer":
		q := r.Session.ContextQuery(
			ctx,
			`SELECT id, chat_id, sender_id, message, reply_to_id, created_at, updated_at
			 FROM messenger_keyspace.messages
			 WHERE chat_id=? AND id>?
			 ORDER BY id ASC LIMIT ?`,
			[]string{":chat_id", ":id", ":limit"}).
			BindMap(map[string]interface{}{
				":chat_id": chatID,
				":id":      cursor.CursorID,
				":limit":   limit,
			})
		if err := q.SelectRelease(&messages); err != nil {
			r.Log.Error("error selecting newer messages: ", "error", err)
			return nil, err
		}

	default:
		if cursor.CursorID == 0 {
			q := r.Session.ContextQuery(
				ctx,
				`SELECT id, chat_id, sender_id, message, reply_to_id, created_at, updated_at
				 FROM messenger_keyspace.messages
				 WHERE chat_id=?
				 ORDER BY id DESC LIMIT ?`,
				[]string{":chat_id", ":limit"}).
				BindMap(map[string]interface{}{
					":chat_id": chatID,
					":limit":   limit,
				})
			if err := q.SelectRelease(&messages); err != nil {
				r.Log.Error("error selecting last messages: ", "error", err)
				return nil, err
			}
		} else {
			q := r.Session.ContextQuery(
				ctx,
				`SELECT id, chat_id, sender_id, message, reply_to_id, created_at, updated_at
				 FROM messenger_keyspace.messages
				 WHERE chat_id=? AND id<?
				 ORDER BY id DESC LIMIT ?`,
				[]string{":chat_id", ":id", ":limit"}).
				BindMap(map[string]interface{}{
					":chat_id": chatID,
					":id":      cursor.CursorID,
					":limit":   limit,
				})
			if err := q.SelectRelease(&messages); err != nil {
				r.Log.Error("error selecting older messages: ", "error", err)
				return nil, err
			}
		}
	}

	for i := range messages {
		messages[i].IsMy = messages[i].SenderID == userID
	}

	return messages, nil
}

func (r *RepositoryMessenger) UpdateMessage(ctx context.Context, message dto.Message) error {
	updateMessage := r.Session.ContextQuery(
		ctx,
		`UPDATE messenger_keyspace.messages
		 SET message=?, updated_at=?
		 WHERE chat_id=? AND id=?`,
		[]string{":message", ":updated_at", ":chat_id", ":id"}).
		BindMap(map[string]interface{}{
			":message":    message.Message,
			":updated_at": message.UpdatedAt,
			":chat_id":    message.ChatID,
			":id":         int64(message.ID),
		})

	if err := updateMessage.ExecRelease(); err != nil {
		r.Log.Error("error with updating message: ", "error", err)
		return err
	}
	return nil
}

func (r *RepositoryMessenger) DeleteMessage(
	ctx context.Context,
	messageID snowflake.ID,
	chatID, senderID gocql.UUID,
) error {
	deleteMessage := r.Session.ContextQuery(
		ctx,
		`DELETE FROM messenger_keyspace.messages WHERE chat_id=? AND id=?`,
		[]string{":chat_id", ":id"}).
		BindMap(map[string]interface{}{
			":chat_id": chatID,
			":id":      int64(messageID),
		})

	if err := deleteMessage.ExecRelease(); err != nil {
		r.Log.Error("error with deleting message: ", "error", err)
		return err
	}
	return nil
}
