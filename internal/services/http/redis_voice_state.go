package servicehttp

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/Flikest/PingVi_backend/internal/delivery/dto"
	"github.com/gocql/gocql"
	"github.com/redis/go-redis/v9"
)

const (
	KeyVoiceRoom = "voice:room:%s"
	VoiceRoomTTL = 24 * time.Hour
)

func (h *MessengerHub) addUserToVoice(ctx context.Context, roomID, userID gocql.UUID) error {
	state := dto.VoiceUserState{
		UserID:   userID,
		Muted:    false,
		Deafened: false,
	}

	data, err := json.Marshal(state)
	if err != nil {
		return err
	}

	key := fmt.Sprintf(KeyVoiceRoom, roomID)
	if err := h.Redis.HSet(ctx, key, userID.String(), data).Err(); err != nil {
		return err
	}

	return h.Redis.Expire(ctx, key, VoiceRoomTTL).Err()
}

func (h *MessengerHub) removeUserFromVoice(ctx context.Context, roomID, userID gocql.UUID) error {
	key := fmt.Sprintf(KeyVoiceRoom, roomID)
	return h.Redis.HDel(ctx, key, userID.String()).Err()
}

func (h *MessengerHub) muteUser(ctx context.Context, roomID, userID gocql.UUID) error {
	return h.updateVoiceUserState(ctx, roomID, userID, func(s *dto.VoiceUserState) {
		s.Muted = true
	})
}

func (h *MessengerHub) unmuteUser(ctx context.Context, roomID, userID gocql.UUID) error {
	return h.updateVoiceUserState(ctx, roomID, userID, func(s *dto.VoiceUserState) {
		s.Muted = false
	})
}

func (h *MessengerHub) listenTurnOff(ctx context.Context, roomID, userID gocql.UUID) error {
	return h.updateVoiceUserState(ctx, roomID, userID, func(s *dto.VoiceUserState) {
		s.Deafened = true
		s.Muted = true
	})
}

func (h *MessengerHub) listernTurnOn(ctx context.Context, roomID, userID gocql.UUID) error {
	return h.updateVoiceUserState(ctx, roomID, userID, func(s *dto.VoiceUserState) {
		s.Deafened = false
	})
}

func (h *MessengerHub) getVoiceRoomUsers(ctx context.Context, roomID gocql.UUID) ([]dto.VoiceUserState, error) {
	key := fmt.Sprintf(KeyVoiceRoom, roomID)

	rawUsers, err := h.Redis.HGetAll(ctx, key).Result()
	if err != nil {
		return nil, err
	}

	users := make([]dto.VoiceUserState, 0, len(rawUsers))
	for _, raw := range rawUsers {
		var state dto.VoiceUserState
		if err := json.Unmarshal([]byte(raw), &state); err != nil {
			h.Log.Warn("failed to unmarshal voice user state", "room_id", roomID, "error", err)
			continue
		}
		users = append(users, state)
	}

	return users, nil
}

func (h *MessengerHub) updateVoiceUserState(ctx context.Context, roomID, userID gocql.UUID, mutate func(*dto.VoiceUserState)) error {
	key := fmt.Sprintf(KeyVoiceRoom, roomID)

	raw, err := h.Redis.HGet(ctx, key, userID.String()).Bytes()
	if err != nil {
		if err == redis.Nil {
			return fmt.Errorf("user %s not in voice room %s", userID, roomID)
		}
		return err
	}

	var state dto.VoiceUserState
	if err := json.Unmarshal(raw, &state); err != nil {
		return err
	}

	mutate(&state)

	updated, err := json.Marshal(state)
	if err != nil {
		return err
	}

	if err := h.Redis.HSet(ctx, key, userID.String(), updated).Err(); err != nil {
		return err
	}

	return h.Redis.Expire(ctx, key, VoiceRoomTTL).Err()
}
