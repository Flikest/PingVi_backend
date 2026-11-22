package servicegrpc

import (
	"context"
	"errors"

	"github.com/gocql/gocql"
)

type MessengerRepository interface {
	SelectPersonalChatID(ctx context.Context, userID, peerID gocql.UUID) (string, error)
}

func (s ServiceMessenger) ChatExists(ctx context.Context, userID, peerID gocql.UUID) (string, error) {
	if userID == (gocql.UUID{}) || peerID == (gocql.UUID{}) {
		s.Log.Error("invalid user id")
		return "", errors.New("invalid user id")
	}

	chat_id, err := s.Repository.SelectPersonalChatID(ctx, userID, peerID)
	if err != nil {
		s.Log.Error("error with selecting personal chat id: ", "error", err)
		return "", err
	}

	return chat_id, nil
}
