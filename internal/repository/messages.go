package repository

import (
	"context"
	"errors"
	"fmt"
	"sort"

	"github.com/Flikest/PingVi_backend/internal/delivery/dto"
	"github.com/bwmarrin/snowflake"
	"github.com/gocql/gocql"
)

func (r *RepositoryMessenger) SelectUnreadCountMessage(
	ctx context.Context, userID, chatID gocql.UUID,
) (int64, error) {
	// 1) позиция прочтения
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

	// 2) бакеты чата
	bucketQuery := r.Session.ContextQuery(
		ctx,
		`SELECT backet_id FROM messenger_keyspace.chat_backets WHERE chat_id=?`,
		[]string{":chat_id"}).
		BindMap(map[string]interface{}{":chat_id": chatID})

	var buckets []int64
	if err := bucketQuery.SelectRelease(&buckets); err != nil {
		r.Log.Error("error getting backet_ids: ", "error", err)
		return 0, err
	}
	if len(buckets) == 0 {
		return 0, nil
	}

	// 3) считаем непрочитанные по каждому бакету
	var totalUnread int64
	for _, bucketID := range buckets {
		countQuery := r.Session.ContextQuery(
			ctx,
			`SELECT COUNT(*) FROM messenger_keyspace.messages
			 WHERE chat_id=? AND backet_id=? AND id>?`,
			[]string{":chat_id", ":backet_id", ":last_read_id"}).
			BindMap(map[string]interface{}{
				":chat_id":      chatID,
				":backet_id":    bucketID,
				":last_read_id": lastReadID,
			})

		var counts []int64
		if err := countQuery.SelectRelease(&counts); err != nil {
			r.Log.Error("error counting unread messages in bucket: ",
				"error", err, "bucket", bucketID)
			return 0, err
		}
		if len(counts) > 0 {
			totalUnread += counts[0]
		}
	}

	return totalUnread, nil
}

func (r *RepositoryMessenger) SelectLastMessageByChatID(
	ctx context.Context, chatID gocql.UUID,
) (*dto.Message, error) {
	// 1) максимальный бакет
	bucketQuery := r.Session.ContextQuery(
		ctx,
		`SELECT backet_id FROM messenger_keyspace.chat_backets WHERE chat_id=?`,
		[]string{":chat_id"}).
		BindMap(map[string]interface{}{":chat_id": chatID})

	var buckets []int64
	if err := bucketQuery.SelectRelease(&buckets); err != nil {
		r.Log.Error("error getting backet_ids: ", "error", err)
		return nil, err
	}
	if len(buckets) == 0 {
		return nil, nil
	}

	// последний бакет — максимальный (backet_id = id/10000 монотонен)
	var lastBucket int64
	for _, b := range buckets {
		if b > lastBucket {
			lastBucket = b
		}
	}

	// 2) последнее сообщение из последнего бакета
	var messages []dto.Message
	msgQuery := r.Session.ContextQuery(
		ctx,
		`SELECT id, chat_id, backet_id, sender_id, message, reply_to_id, created_at, updated_at
		 FROM messenger_keyspace.messages
		 WHERE chat_id=? AND backet_id=?
		 ORDER BY id DESC LIMIT 1`,
		[]string{":chat_id", ":backet_id"}).
		BindMap(map[string]interface{}{
			":chat_id":   chatID,
			":backet_id": lastBucket,
		})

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
	bucketQuery := r.Session.ContextQuery(
		ctx,
		`SELECT backet_id FROM messenger_keyspace.chat_backets WHERE chat_id=?`,
		[]string{":chat_id"}).
		BindMap(map[string]interface{}{":chat_id": chatID})

	var buckets []int64
	if err := bucketQuery.SelectRelease(&buckets); err != nil {
		r.Log.Error("error getting backets for delete: ", "error", err)
		return err
	}

	for _, b := range buckets {
		del := r.Session.ContextQuery(
			ctx,
			`DELETE FROM messenger_keyspace.messages WHERE chat_id=? AND backet_id=?`,
			[]string{":chat_id", ":backet_id"}).
			BindMap(map[string]interface{}{
				":chat_id":   chatID,
				":backet_id": b,
			})

		if err := del.ExecRelease(); err != nil {
			r.Log.Error("error with deleting messages bucket: ", "error", err, "backet", b)
			return err
		}
	}

	// почистить chat_backets
	if err := r.Session.ContextQuery(
		ctx,
		`DELETE FROM messenger_keyspace.chat_backets WHERE chat_id=?`,
		[]string{":chat_id"}).
		BindMap(map[string]interface{}{":chat_id": chatID}).
		ExecRelease(); err != nil {
		r.Log.Error("error with deleting chat_backets: ", "error", err)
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
	backetID := int64(message.ID) / 10000

	addMessage := r.Session.ContextQuery(
		ctx,
		`INSERT INTO messenger_keyspace.messages
		 (id, chat_id, backet_id, sender_id, message, reply_to_id, created_at)
		 VALUES (?,?,?,?,?,?,?)`,
		[]string{
			":id", ":chat_id", ":backet_id", ":sender_id",
			":message", ":reply_to_id", ":created_at",
		}).
		BindMap(map[string]interface{}{
			":id":          int64(message.ID),
			":chat_id":     message.ChatID,
			":backet_id":   backetID,
			":sender_id":   message.SenderID,
			":message":     message.Message,
			":reply_to_id": message.ReplyToID,
			":created_at":  message.CreatedAt,
		})

	if err := addMessage.ExecRelease(); err != nil {
		r.Log.Error("error with inserting message: ", "error", err)
		return err
	}

	if err := r.Session.ContextQuery(
		ctx,
		`INSERT INTO messenger_keyspace.chat_backets (chat_id, backet_id) VALUES (?, ?)`,
		[]string{":chat_id", ":backet_id"}).
		BindMap(map[string]interface{}{
			":chat_id":   message.ChatID,
			":backet_id": backetID,
		}).ExecRelease(); err != nil {
		r.Log.Error("error with inserting chat_backet: ", "error", err)
		return err
	}

	return nil
}

func (r *RepositoryMessenger) SelectMessagesByChatID(
	ctx context.Context, chatID, userID gocql.UUID,
) ([]dto.Message, error) {
	bucketQuery := r.Session.ContextQuery(
		ctx,
		`SELECT backet_id FROM messenger_keyspace.chat_backets WHERE chat_id=?`,
		[]string{":chat_id"}).
		BindMap(map[string]interface{}{":chat_id": chatID})

	var buckets []int64
	if err := bucketQuery.SelectRelease(&buckets); err != nil {
		r.Log.Error("error getting backet_ids: ", "error", err)
		return nil, err
	}
	if len(buckets) == 0 {
		return []dto.Message{}, nil
	}

	var allMessages []dto.Message
	for _, bucketID := range buckets {
		q := r.Session.ContextQuery(
			ctx,
			`SELECT id, chat_id, backet_id, sender_id, message, reply_to_id, created_at, updated_at
			 FROM messenger_keyspace.messages
			 WHERE chat_id=? AND backet_id=?`,
			[]string{":chat_id", ":backet_id"}).
			BindMap(map[string]interface{}{
				":chat_id":   chatID,
				":backet_id": bucketID,
			})

		var messages []dto.Message
		if err := q.SelectRelease(&messages); err != nil {
			r.Log.Error("error with selecting messages from bucket: ",
				"error", err, "backet", bucketID)
			return nil, err
		}
		allMessages = append(allMessages, messages...)
	}

	for i := range allMessages {
		allMessages[i].IsMy = allMessages[i].SenderID == userID
	}

	for i := range allMessages {
		m := &allMessages[i]
		fmt.Printf("sender id: %s; bucket id: %s\n", m.SenderID, m.BacketID)
	}

	sort.Slice(allMessages, func(i, j int) bool {
		return allMessages[i].ID > allMessages[j].ID
	})

	return allMessages, nil
}

func (r *RepositoryMessenger) UpdateMessage(ctx context.Context, message dto.Message) error {
	backetID := int64(message.ID) / 10000

	updateMessage := r.Session.ContextQuery(
		ctx,
		`UPDATE messenger_keyspace.messages
		 SET message=?, updated_at=?
		 WHERE chat_id=? AND backet_id=? AND id=?`,
		[]string{":message", ":updated_at", ":chat_id", ":backet_id", ":id"}).
		BindMap(map[string]interface{}{
			":message":    message.Message,
			":updated_at": message.UpdatedAt,
			":chat_id":    message.ChatID,
			":backet_id":  backetID,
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
	backetID := int64(messageID) / 10000

	deleteMessage := r.Session.ContextQuery(
		ctx,
		`DELETE FROM messenger_keyspace.messages WHERE chat_id=? AND backet_id=? AND id=?`,
		[]string{":chat_id", ":backet_id", ":id"}).
		BindMap(map[string]interface{}{
			":chat_id":   chatID,
			":backet_id": backetID,
			":id":        int64(messageID),
		})

	if err := deleteMessage.ExecRelease(); err != nil {
		r.Log.Error("error with deleting message: ", "error", err)
		return err
	}
	return nil
}
