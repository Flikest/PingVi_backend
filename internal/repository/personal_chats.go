package repository

import (
	"bytes"
	"context"
	"errors"
	"time"

	"github.com/Flikest/PingVi_backend/internal/delivery/dto"
	"github.com/gocql/gocql"
)

func (r *RepositoryMessenger) CreatePersonalChat(ctx context.Context, personalChat dto.PersonalChat) (dto.PersonalChat, error) {
	now := time.Now()

	userLow, userHigh := personalChat.User1ID, personalChat.User2ID
	if bytes.Compare(userLow[:], userHigh[:]) > 0 {
		userLow, userHigh = userHigh, userLow
	}

	if err := r.Session.ContextQuery(
		ctx,
		`INSERT INTO messenger_keyspace.personal_chats (id, user1_id, user2_id, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?)`,
		[]string{":id", ":user1_id", ":user2_id", ":created_at", ":updated_at"}).
		BindMap(map[string]interface{}{
			":id":         personalChat.ID,
			":user1_id":   personalChat.User1ID,
			":user2_id":   personalChat.User2ID,
			":created_at": now,
			":updated_at": now,
		}).ExecRelease(); err != nil {
		r.Log.Error("error with inserting personalChat: ", "error", err)
		return dto.PersonalChat{}, err
	}

	if err := r.Session.ContextQuery(
		ctx,
		`INSERT INTO messenger_keyspace.personal_chats_by_pair (user_low, user_high, chat_id, created_at)
		 VALUES (?, ?, ?, ?)`,
		[]string{":user_low", ":user_high", ":chat_id", ":created_at"}).
		BindMap(map[string]interface{}{
			":user_low":   userLow,
			":user_high":  userHigh,
			":chat_id":    personalChat.ID,
			":created_at": now,
		}).ExecRelease(); err != nil {
		r.Log.Error("error with inserting personalChat to by_pair: ", "error", err)
		return dto.PersonalChat{}, err
	}

	insertByUser := func(userID, peerID gocql.UUID) error {
		return r.Session.ContextQuery(
			ctx,
			`INSERT INTO messenger_keyspace.personal_chats_by_user (user_id, chat_id, peer_id, created_at)
			 VALUES (?, ?, ?, ?)`,
			[]string{":user_id", ":chat_id", ":peer_id", ":created_at"}).
			BindMap(map[string]interface{}{
				":user_id":    userID,
				":chat_id":    personalChat.ID,
				":peer_id":    peerID,
				":created_at": now,
			}).ExecRelease()
	}

	if err := insertByUser(personalChat.User1ID, personalChat.User2ID); err != nil {
		r.Log.Error("error with inserting personalChat to by_user (user1): ", "error", err)
		return dto.PersonalChat{}, err
	}
	if err := insertByUser(personalChat.User2ID, personalChat.User1ID); err != nil {
		r.Log.Error("error with inserting personalChat to by_user (user2): ", "error", err)
		return dto.PersonalChat{}, err
	}

	personalChat.CreatedAt = now
	return personalChat, nil
}

func (r *RepositoryMessenger) SelectPersonalChatMemberIdsByUserId(ctx context.Context, userID gocql.UUID) ([]gocql.UUID, error) {
	query := r.Session.ContextQuery(
		ctx,
		`SELECT peer_id FROM messenger_keyspace.personal_chats_by_user WHERE user_id = ?`,
		[]string{":user_id"}).
		BindMap(map[string]interface{}{":user_id": userID})

	var peerIDs []gocql.UUID
	if err := query.SelectRelease(&peerIDs); err != nil {
		r.Log.Error("error with selecting personal chat peer ids: ", "error", err)
		return nil, err
	}
	return peerIDs, nil
}

func (r *RepositoryMessenger) SelectPersonalChatID(ctx context.Context, userID, peerID gocql.UUID) (string, error) {
	userLow, userHigh := userID, peerID
	if bytes.Compare(userID[:], peerID[:]) > 0 {
		userLow, userHigh = peerID, userID
	}

	query := r.Session.ContextQuery(
		ctx,
		`SELECT chat_id FROM messenger_keyspace.personal_chats_by_pair WHERE user_low = :user_low AND user_high = :user_high`,
		[]string{":user_low", ":user_high"},
	).BindMap(map[string]interface{}{
		":user_low":  userLow,
		":user_high": userHigh,
	})

	var chatID gocql.UUID
	err := query.GetRelease(&chatID)
	if err != nil {
		if errors.Is(err, gocql.ErrNotFound) {
			return "-", nil
		}
		r.Log.Error("error getting personal chat id: ", "error", err)
		return "", err
	}

	return chatID.String(), nil
}

func (r *RepositoryMessenger) SelectPersonalChats(ctx context.Context, userID gocql.UUID) ([]dto.PersonalChatResponse, error) {
	query := r.Session.ContextQuery(
		ctx,
		`SELECT chat_id, peer_id, created_at
		 FROM messenger_keyspace.personal_chats_by_user
		 WHERE user_id = ?`,
		[]string{":user_id"}).
		BindMap(map[string]interface{}{":user_id": userID})

	var rows []struct {
		ChatID    gocql.UUID `cql:"chat_id"`
		PeerID    gocql.UUID `cql:"peer_id"`
		CreatedAt time.Time  `cql:"created_at"`
	}
	if err := query.SelectRelease(&rows); err != nil {
		r.Log.Error("error with selecting personal chats by user: ", "error", err)
		return nil, err
	}

	response := make([]dto.PersonalChatResponse, 0, len(rows))
	for _, row := range rows {
		response = append(response, dto.PersonalChatResponse{
			ID:        row.ChatID,
			UserID:    row.PeerID,
			CreatedAt: row.CreatedAt,
		})
	}
	return response, nil
}

func (r *RepositoryMessenger) DeletePersonalChat(ctx context.Context, personalChat dto.DeletePersonalChat) (gocql.UUID, error) {
	q := r.Session.ContextQuery(
		ctx,
		`SELECT user1_id, user2_id FROM messenger_keyspace.personal_chats WHERE id = ?`,
		[]string{":id"}).
		BindMap(map[string]interface{}{":id": personalChat.ID})

	var row struct {
		User1ID gocql.UUID `cql:"user1_id"`
		User2ID gocql.UUID `cql:"user2_id"`
	}
	if err := q.Scan(&row.User1ID, &row.User2ID); err != nil {
		r.Log.Error("error with selecting personal chat for delete: ", "error", err)
		return gocql.UUID{}, err
	}

	userLow, userHigh := row.User1ID, row.User2ID
	if bytes.Compare(userLow[:], userHigh[:]) > 0 {
		userLow, userHigh = userHigh, userLow
	}

	if err := r.Session.ContextQuery(
		ctx,
		`DELETE FROM messenger_keyspace.personal_chats WHERE id=?`,
		[]string{":id"}).
		BindMap(map[string]interface{}{":id": personalChat.ID}).
		ExecRelease(); err != nil {
		r.Log.Error("error with deleting personal chat: ", "error", err)
		return gocql.UUID{}, err
	}

	if err := r.Session.ContextQuery(
		ctx,
		`DELETE FROM messenger_keyspace.personal_chats_by_pair WHERE user_low=? AND user_high=?`,
		[]string{":user_low", ":user_high"}).
		BindMap(map[string]interface{}{
			":user_low":  userLow,
			":user_high": userHigh,
		}).ExecRelease(); err != nil {
		r.Log.Error("error with deleting personal chat from by_pair: ", "error", err)
		return gocql.UUID{}, err
	}

	for _, pair := range [][2]gocql.UUID{{row.User1ID, personalChat.ID}, {row.User2ID, personalChat.ID}} {
		if err := r.Session.ContextQuery(
			ctx,
			`DELETE FROM messenger_keyspace.personal_chats_by_user WHERE user_id=? AND chat_id=?`,
			[]string{":user_id", ":chat_id"}).
			BindMap(map[string]interface{}{
				":user_id": pair[0],
				":chat_id": pair[1],
			}).ExecRelease(); err != nil {
			r.Log.Error("error with deleting personal chat from by_user: ", "error", err)
			return gocql.UUID{}, err
		}
	}

	return personalChat.ID, nil
}

func (r *RepositoryMessenger) SelectPersonalChatUsers(
	ctx context.Context, chatID gocql.UUID,
) (gocql.UUID, gocql.UUID, error) {
	query := r.Session.ContextQuery(
		ctx,
		`SELECT user1_id, user2_id FROM messenger_keyspace.personal_chats WHERE id=?`,
		[]string{":id"}).
		BindMap(map[string]interface{}{":id": chatID})

	var user1ID, user2ID gocql.UUID
	if err := query.Scan(&user1ID, &user2ID); err != nil {
		r.Log.Error("error with selecting user1 and user2 from personal chat", "error", err)
		return gocql.UUID{}, gocql.UUID{}, err
	}
	return user1ID, user2ID, nil
}

func (r *RepositoryMessenger) IsBelongsToChat(ctx context.Context, userID, chatID gocql.UUID) (bool, error) {
	query := r.Session.ContextQuery(
		ctx,
		`SELECT user1_id, user2_id FROM messenger_keyspace.personal_chats WHERE id = :id`,
		[]string{":id"},
	).BindMap(map[string]interface{}{":id": chatID})

	var user1ID, user2ID gocql.UUID
	if err := query.Scan(&user1ID, &user2ID); err != nil {
		if errors.Is(err, gocql.ErrNotFound) {
			return false, gocql.ErrNotFound
		}
		r.Log.Error("error with selecting user1 and user2 from personal chat", "error", err)
		return false, err
	}
	if userID != user1ID && userID != user2ID {
		return false, errors.New("not enough rights")
	}
	return true, nil
}
