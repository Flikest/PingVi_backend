package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Flikest/PingVi_backend/internal/delivery/dto"
	"github.com/gocql/gocql"
)

func (r *RepositoryMessenger) IsChannelMuted(ctx context.Context, channelID, userID gocql.UUID) (bool, error) {
	selectMuted := r.Session.ContextQuery(
		ctx,
		`SELECT is_muted FROM messenger_keyspace.channel_members WHERE channel_id=? AND user_id=?`,
		[]string{":channel_id", ":user_id"}).
		BindMap(map[string]interface{}{
			":channel_id": channelID,
			":user_id":    userID,
		})

	var isMuted bool
	if err := selectMuted.Scan(&isMuted); err != nil {
		if errors.Is(err, gocql.ErrNotFound) {
			return false, nil
		}
		r.Log.Error("error with selecting is_muted from channel members", "error", err,
			"channel_id", channelID, "user_id", userID)
		return false, err
	}

	return isMuted, nil
}

func (r *RepositoryMessenger) SelectChannelOwnerID(ctx context.Context, channelID gocql.UUID) (gocql.UUID, error) {
	query := r.Session.ContextQuery(
		ctx,
		`SELECT owner_id FROM messenger_keyspace.channels WHERE id=?`,
		[]string{":id"}).
		BindMap(map[string]interface{}{
			":id": channelID,
		})

	var ownerID gocql.UUID
	if err := query.Scan(&ownerID); err != nil {
		if errors.Is(err, gocql.ErrNotFound) {
			return gocql.UUID{}, err
		}
		r.Log.Error("error with selecting owner id from channel", "error", err,
			"channel_id", channelID)
		return gocql.UUID{}, err
	}

	return ownerID, nil
}

func (r *RepositoryMessenger) SelectChannelIdsByUserId(ctx context.Context, userID gocql.UUID) ([]gocql.UUID, error) {
	query := r.Session.ContextQuery(
		ctx,
		`SELECT channel_id FROM messenger_keyspace.channel_members_by_user WHERE user_id=?`,
		[]string{":user_id"}).
		BindMap(map[string]interface{}{
			":user_id": userID,
		})

	var chatsID []gocql.UUID
	if err := query.SelectRelease(&chatsID); err != nil {
		r.Log.Error("error with selecting chats by user id: ", "error", err)
		return nil, err
	}

	return chatsID, nil
}

func (r *RepositoryMessenger) SelectChannelMemberIds(ctx context.Context, id gocql.UUID) ([]gocql.UUID, error) {
	query := r.Session.ContextQuery(
		ctx,
		`SELECT user_id FROM messenger_keyspace.channel_members WHERE channel_id=?`,
		[]string{":channel_id"}).
		BindMap(map[string]interface{}{
			":channel_id": id,
		})

	var membersID []gocql.UUID
	if err := query.SelectRelease(&membersID); err != nil {
		r.Log.Error("error with selecting members by channel id: ", "error", err)
		return nil, err
	}

	return membersID, nil
}

func (r *RepositoryMessenger) SelectChannelMembers(ctx context.Context, channelID gocql.UUID) ([]dto.ChannelMember, error) {
	query := r.Session.ContextQuery(ctx,
		`SELECT channel_id, user_id, role_id, joined_at, is_muted
		 FROM messenger_keyspace.channel_members WHERE channel_id = ?`,
		[]string{":channel_id"}).
		BindMap(map[string]interface{}{
			":channel_id": channelID,
		})

	var members []dto.ChannelMember
	if err := query.SelectRelease(&members); err != nil {
		r.Log.Error("error with selecting channel members", "error", err,
			"channel_id", channelID)
		return nil, err
	}
	return members, nil
}

func (r *RepositoryMessenger) InsertChannel(ctx context.Context, channel dto.Channel) error {
	createChannel := r.Session.ContextQuery(
		ctx,
		`
		INSERT INTO messenger_keyspace.channels(id, name, description, owner_id, icon_urls, is_public, created_at)
		VALUES (?,?,?,?,?,?,?)
		`,
		[]string{
			":id",
			":name",
			":description",
			":owner_id",
			":icon_urls",
			":is_public",
			":created_at",
		}).BindMap(map[string]interface{}{
		":id":          channel.ID,
		":name":        channel.Name,
		":description": channel.Description,
		":owner_id":    channel.OwnerID,
		":icon_urls":   channel.IconURLs,
		":is_public":   channel.IsPublic,
		":created_at":  channel.CreatedAt,
	})

	if err := createChannel.ExecRelease(); err != nil {
		r.Log.Error("error with inserting channel: ", "error", err)
		return err
	}

	if channel.IsPublic {
		if err := r.upsertPublicCommunity(ctx, channel.ID, "channel", channel.Name, channel.Description, channel.IconURLs, channel.OwnerID, channel.CreatedAt); err != nil {
			r.Log.Error("error inserting channel to search table: ", "error", err)
			return err
		}
	}

	return nil
}

func (r *RepositoryMessenger) InsertChannelMember(ctx context.Context, member dto.ChannelMember) error {
	insertMember := r.Session.ContextQuery(
		ctx,
		`
		INSERT INTO messenger_keyspace.channel_members (channel_id, user_id, role_id, joined_at)
		VALUES (?, ?, ?, ?)
		`,
		[]string{
			":channel_id",
			":user_id",
			":role_id",
			":joined_at",
		}).
		BindMap(map[string]interface{}{
			":channel_id": member.ChannelID,
			":user_id":    member.UserID,
			":role_id":    member.RoleID,
			":joined_at":  member.JoinedAt,
		})

	if err := insertMember.ExecRelease(); err != nil {
		r.Log.Error("error with inserting member: ", "error", err)
		return err
	}

	insertByUser := r.Session.ContextQuery(
		ctx,
		`
		INSERT INTO messenger_keyspace.channel_members_by_user (user_id, channel_id, role_id, joined_at)
		VALUES (?, ?, ?, ?)
		`,
		[]string{
			":user_id",
			":channel_id",
			":role_id",
			":joined_at",
		}).
		BindMap(map[string]interface{}{
			":user_id":    member.UserID,
			":channel_id": member.ChannelID,
			":role_id":    member.RoleID,
			":joined_at":  member.JoinedAt,
		})

	if err := insertByUser.ExecRelease(); err != nil {
		r.Log.Error("error with inserting member to channel_members_by_user: ", "error", err)
		return err
	}

	return nil
}

func (r *RepositoryMessenger) IsBelongChannel(ctx context.Context, channelID, userID gocql.UUID) (bool, error) {
	query := r.Session.ContextQuery(
		ctx,
		`SELECT user_id FROM messenger_keyspace.channel_members WHERE channel_id = ? AND user_id = ? LIMIT 1`,
		[]string{":channel_id", ":user_id"}).
		BindMap(map[string]interface{}{
			":channel_id": channelID,
			":user_id":    userID,
		})

	var scanUserID gocql.UUID
	if err := query.Scan(&scanUserID); err != nil {
		if errors.Is(err, gocql.ErrNotFound) {
			return false, nil
		}
		r.Log.Error("error with checking belonging to channel", "error", err,
			"channel_id", channelID, "user_id", userID)
		return false, err
	}

	return true, nil
}

func (r *RepositoryMessenger) SelectChannelNameByID(ctx context.Context, channelID gocql.UUID) (string, error) {
	query := r.Session.ContextQuery(
		ctx,
		`SELECT name FROM messenger_keyspace.channels WHERE id=?`,
		[]string{":id"}).
		BindMap(map[string]interface{}{
			":id": channelID,
		})

	var name string
	if err := query.Scan(&name); err != nil {
		if errors.Is(err, gocql.ErrNotFound) {
			return "", err
		}
		r.Log.Error("error with selecting channel name", "error", err,
			"channel_id", channelID)
		return "", err
	}

	return name, nil
}

func (r *RepositoryMessenger) SelectChannelByID(ctx context.Context, channelID gocql.UUID) (dto.Channel, error) {
	query := r.Session.ContextQuery(
		ctx,
		`SELECT id, name, description, created_at FROM messenger_keyspace.channels WHERE id = :id`,
		[]string{":id"},
	).BindMap(map[string]interface{}{
		":id": channelID,
	})

	var channel dto.Channel
	if err := query.Scan(
		&channel.ID,
		&channel.Name,
		&channel.Description,
		&channel.CreatedAt,
	); err != nil {
		if errors.Is(err, gocql.ErrNotFound) {
			return dto.Channel{}, err
		}
		r.Log.Error("error with selecting channel", "error", err, "channel_id", channelID)
		return dto.Channel{}, err
	}

	return channel, nil
}

func (r *RepositoryMessenger) SelectChannels(ctx context.Context, userID gocql.UUID) ([]dto.Channel, error) {
	selectMembers := r.Session.ContextQuery(
		ctx,
		`SELECT channel_id FROM messenger_keyspace.channel_members_by_user WHERE user_id = ?`,
		nil,
	).Bind(userID)

	var channelIDs []gocql.UUID
	if err := selectMembers.SelectRelease(&channelIDs); err != nil {
		r.Log.Error("error with selecting channel members by user id",
			"error", err,
			"user_id", userID,
		)
		return nil, err
	}

	if len(channelIDs) == 0 {
		return []dto.Channel{}, nil
	}

	placeholders := make([]string, len(channelIDs))
	args := make([]interface{}, len(channelIDs))
	for i, id := range channelIDs {
		placeholders[i] = "?"
		args[i] = id
	}

	queryStr := fmt.Sprintf(
		`SELECT id, name, description, owner_id, icon_urls, is_public, created_at, updated_at
		 FROM messenger_keyspace.channels
		 WHERE id IN (%s)`,
		strings.Join(placeholders, ", "),
	)

	query := r.Session.ContextQuery(ctx, queryStr, nil).Bind(args...)

	var channels []dto.Channel
	if err := query.SelectRelease(&channels); err != nil {
		r.Log.Error("error with selecting channels by ids",
			"error", err,
			"user_id", userID,
			"channel_ids_count", len(channelIDs),
		)
		return nil, err
	}

	return channels, nil
}

func (r *RepositoryMessenger) UpdateChannelMember(ctx context.Context, member dto.ChannelMember) error {
	var current struct {
		RoleID   gocql.UUID `db:"role_id"`
		Nickname string     `db:"nickname"`
		IsMuted  bool       `db:"is_muted"`
	}

	selectMember := r.Session.ContextQuery(
		ctx,
		`
		SELECT role_id, nickname, is_muted
		FROM messenger_keyspace.channel_members
		WHERE channel_id=? AND user_id=?
		`,
		[]string{":channel_id", ":user_id"},
	).BindMap(map[string]interface{}{
		":channel_id": member.ChannelID,
		":user_id":    member.UserID,
	})

	if err := selectMember.GetRelease(&current); err != nil {
		r.Log.Error("error selecting current channel member: ", "error", err)
		return err
	}

	nickname := member.Nickname
	if nickname == "" {
		nickname = current.Nickname
	}

	roleID := member.RoleID
	if roleID == (gocql.UUID{}) {
		roleID = current.RoleID
	}

	updateMember := r.Session.ContextQuery(
		ctx,
		`
		UPDATE messenger_keyspace.channel_members
		SET is_muted=?, role_id=?, nickname=?
		WHERE channel_id=? AND user_id=?
		`,
		[]string{":is_muted", ":role_id", ":nickname", ":channel_id", ":user_id"},
	).BindMap(map[string]interface{}{
		":is_muted":   member.IsMuted,
		":role_id":    roleID,
		":nickname":   nickname,
		":channel_id": member.ChannelID,
		":user_id":    member.UserID,
	})

	if err := updateMember.ExecRelease(); err != nil {
		r.Log.Error("error updating channel member: ", "error", err)
		return err
	}

	if current.RoleID != roleID {
		updateByUser := r.Session.ContextQuery(
			ctx,
			`
			UPDATE messenger_keyspace.channel_members_by_user
			SET role_id=?
			WHERE user_id=? AND channel_id=?
			`,
			[]string{":role_id", ":user_id", ":channel_id"},
		).BindMap(map[string]interface{}{
			":role_id":    roleID,
			":user_id":    member.UserID,
			":channel_id": member.ChannelID,
		})

		if err := updateByUser.ExecRelease(); err != nil {
			r.Log.Error("error updating channel_members_by_user: ", "error", err)
			return err
		}

		if current.RoleID != (gocql.UUID{}) {
			deleteOldRole := r.Session.ContextQuery(
				ctx,
				`
				DELETE FROM messenger_keyspace.channel_members_by_role
				WHERE channel_id=? AND role_id=? AND user_id=?
				`,
				[]string{":channel_id", ":role_id", ":user_id"},
			).BindMap(map[string]interface{}{
				":channel_id": member.ChannelID,
				":role_id":    current.RoleID,
				":user_id":    member.UserID,
			})

			if err := deleteOldRole.ExecRelease(); err != nil {
				r.Log.Error("error deleting old role from channel_members_by_role: ", "error", err)
				return err
			}
		}

		if roleID != (gocql.UUID{}) {
			insertNewRole := r.Session.ContextQuery(
				ctx,
				`
				INSERT INTO messenger_keyspace.channel_members_by_role (channel_id, role_id, user_id)
				VALUES (?, ?, ?)
				`,
				[]string{":channel_id", ":role_id", ":user_id"},
			).BindMap(map[string]interface{}{
				":channel_id": member.ChannelID,
				":role_id":    roleID,
				":user_id":    member.UserID,
			})

			if err := insertNewRole.ExecRelease(); err != nil {
				r.Log.Error("error inserting new role into channel_members_by_role: ", "error", err)
				return err
			}
		}
	}

	return nil
}

func (r *RepositoryMessenger) UpdateChannel(ctx context.Context, channel dto.Channel) error {
	oldName, err := r.SelectChannelNameByID(ctx, channel.ID)
	if err != nil {
		return err
	}

	_ = r.deletePublicCommunity(ctx, channel.ID, oldName)

	if channel.IsPublic {
		if err := r.upsertPublicCommunity(ctx, channel.ID, "channel", channel.Name, channel.Description, channel.IconURLs, channel.OwnerID, channel.CreatedAt); err != nil {
			r.Log.Error("error updating channel in search table: ", "error", err)
			return err
		}
	}

	updateChannel := r.Session.ContextQuery(
		ctx,
		`
		UPDATE messenger_keyspace.channels
		SET name=?, description=?, icon_urls=?, is_public=?, updated_at=?
		WHERE id=?
		`, []string{
			":name",
			":description",
			":icon_urls",
			":is_public",
			":updated_at",
			":id"}).
		BindMap(map[string]interface{}{
			":name":        channel.Name,
			":description": channel.Description,
			":icon_urls":   channel.IconURLs,
			":is_public":   channel.IsPublic,
			":updated_at":  channel.UpdatedAt,
			":id":          channel.ID,
		})

	if err := updateChannel.ExecRelease(); err != nil {
		r.Log.Error("error with updating channel: ", "error", err)
		return err
	}

	return nil
}

func (r *RepositoryMessenger) DeleteChannelMemberByUserID(ctx context.Context, channelID, userID gocql.UUID) error {
	deleteMember := r.Session.ContextQuery(
		ctx,
		`DELETE FROM messenger_keyspace.channel_members WHERE user_id=? AND channel_id=?`,
		[]string{
			":user_id",
			":channel_id",
		}).
		BindMap(map[string]interface{}{
			":user_id":    userID,
			":channel_id": channelID,
		})

	if err := deleteMember.ExecRelease(); err != nil {
		r.Log.Error("error with deleting member from channel: ", "error", err)
		return err
	}

	return nil
}

func (r *RepositoryMessenger) DeleteChannelMember(ctx context.Context, channelID, userID gocql.UUID) error {
	if err := r.Session.ContextQuery(
		ctx,
		`DELETE FROM messenger_keyspace.channel_members WHERE channel_id=? AND user_id=?`,
		[]string{
			":channel_id",
			":user_id",
		}).
		BindMap(map[string]interface{}{
			":channel_id": channelID,
			":user_id":    userID,
		}).ExecRelease(); err != nil {
		r.Log.Error("error with deleting member from channel: ", "error", err)
		return err
	}

	if err := r.Session.ContextQuery(
		ctx,
		`DELETE FROM messenger_keyspace.channel_members_by_user WHERE user_id=? AND channel_id=?`,
		[]string{
			":user_id",
			":channel_id",
		}).
		BindMap(map[string]interface{}{
			":user_id":    userID,
			":channel_id": channelID,
		}).ExecRelease(); err != nil {
		r.Log.Error("error with deleting member from channel_members_by_user: ", "error", err)
		return err
	}

	return nil
}

func (r *RepositoryMessenger) DeleteChannelRolesByChannelID(ctx context.Context, channelID gocql.UUID) error {
	deleteRole := r.Session.ContextQuery(
		ctx,
		`DELETE FROM messenger_keyspace.channel_roles WHERE channel_id = ?`,
		[]string{":channel_id"}).
		BindMap(map[string]interface{}{
			":channel_id": channelID,
		})

	if err := deleteRole.ExecRelease(); err != nil {
		r.Log.Error("error with deleting roles from chat: ", "error", err)
		return err
	}

	return nil
}

func (r *RepositoryMessenger) DeleteChannelMembersByChannelID(ctx context.Context, channelID gocql.UUID) error {
	userIDs, err := r.SelectChannelMemberIds(ctx, channelID)
	if err != nil {
		r.Log.Error("error with selecting member ids for deletion: ", "error", err)
		return err
	}

	for _, uid := range userIDs {
		if err := r.Session.ContextQuery(
			ctx,
			`DELETE FROM messenger_keyspace.channel_members_by_user WHERE user_id=? AND channel_id=?`,
			[]string{
				":user_id",
				":channel_id",
			}).
			BindMap(map[string]interface{}{
				":user_id":    uid,
				":channel_id": channelID,
			}).ExecRelease(); err != nil {
			r.Log.Error("error with deleting member from channel_members_by_user: ", "error", err)
			return err
		}
	}

	if err := r.Session.ContextQuery(
		ctx,
		`DELETE FROM messenger_keyspace.channel_members WHERE channel_id=?`,
		[]string{
			":channel_id",
		}).
		BindMap(map[string]interface{}{
			":channel_id": channelID,
		}).ExecRelease(); err != nil {
		r.Log.Error("error with deleting members from chat: ", "error", err)
		return err
	}

	return nil
}

func (r *RepositoryMessenger) DeleteChannelByID(ctx context.Context, channelID gocql.UUID) error {
	name, err := r.SelectChannelNameByID(ctx, channelID)
	if err == nil {
		_ = r.deletePublicCommunity(ctx, channelID, name)
	}

	deleteChannel := r.Session.ContextQuery(
		ctx,
		`
		DELETE FROM messenger_keyspace.channels WHERE id=?
		`,
		[]string{
			":id",
		}).
		BindMap(map[string]interface{}{
			":id": channelID,
		})

	if err := deleteChannel.ExecRelease(); err != nil {
		r.Log.Error("error with deleting channel: ", "error", err)
		return err
	}

	return nil
}
