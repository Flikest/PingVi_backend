package repository

import (
	"context"
	"errors"
	"time"

	"github.com/Flikest/PingVi_backend/internal/delivery/dto"
	"github.com/gocql/gocql"
)

func (r *RepositoryMessenger) getMemberRoleID(ctx context.Context, channelID, userID gocql.UUID) (gocql.UUID, error) {
	query := r.Session.ContextQuery(
		ctx,
		`SELECT role_id FROM messenger_keyspace.channel_members WHERE channel_id=? AND user_id=?`,
		[]string{":channel_id", ":user_id"}).
		BindMap(map[string]interface{}{
			":channel_id": channelID,
			":user_id":    userID,
		})

	var roleID gocql.UUID
	if err := query.Scan(&roleID); err != nil {
		if errors.Is(err, gocql.ErrNotFound) {
			return gocql.UUID{}, nil
		}
		return gocql.UUID{}, err
	}
	return roleID, nil
}

func (r *RepositoryMessenger) SelectPermissions(ctx context.Context, userID, topicID gocql.UUID) (string, error) {
	channelID, err := r.SelectChannelIDByTopicID(ctx, topicID)
	if err != nil {
		if errors.Is(err, gocql.ErrNotFound) {
			channelID = topicID
		} else {
			r.Log.Error("error with selecting channel id by topic id: ", "error", err)
			return "", err
		}
	}

	selectUserRole := r.Session.ContextQuery(
		ctx,
		`SELECT role_id FROM messenger_keyspace.channel_members WHERE channel_id=? AND user_id=?`,
		[]string{":channel_id", ":user_id"}).
		BindMap(map[string]interface{}{
			":channel_id": channelID,
			":user_id":    userID,
		})

	var userRoleID gocql.UUID
	if err := selectUserRole.Scan(&userRoleID); err != nil {
		r.Log.Error("error with selecting user role id: ", "error", err)
		return "", err
	}

	selectPermissions := r.Session.ContextQuery(
		ctx,
		`SELECT permissions FROM messenger_keyspace.channel_roles WHERE channel_id=? AND id=?`,
		[]string{":channel_id", ":id"}).
		BindMap(map[string]interface{}{
			":channel_id": channelID,
			":id":         userRoleID,
		})

	var permissions string
	if err := selectPermissions.Scan(&permissions); err != nil {
		r.Log.Error("error with selecting permissions: ", "error", err)
		return "", err
	}

	return permissions, nil
}

func (r *RepositoryMessenger) InsertChannelRole(ctx context.Context, role dto.Role) error {
	now := time.Now()

	createRole := r.Session.ContextQuery(
		ctx,
		`
		INSERT INTO messenger_keyspace.channel_roles
		(channel_id, id, name, color, permissions, is_mentionable, is_default, created_at, updated_at)
		VALUES (?,?,?,?,?,?,?,?,?)
		`, []string{
			":channel_id", ":id", ":name", ":color", ":permissions",
			":is_mentionable", ":is_default", ":created_at", ":updated_at",
		}).BindMap(map[string]interface{}{
		":channel_id":     role.ChannelID,
		":id":             role.ID,
		":name":           role.Name,
		":color":          role.Color,
		":permissions":    role.Permissions,
		":is_mentionable": role.IsMentionable,
		":is_default":     role.IsDefault,
		":created_at":     now,
		":updated_at":     now,
	})

	if err := createRole.ExecRelease(); err != nil {
		r.Log.Error("error with inserting role", "error", err)
		return err
	}

	if role.IsDefault {
		if err := r.Session.ContextQuery(
			ctx,
			`INSERT INTO messenger_keyspace.default_role_by_channel (channel_id, role_id) VALUES (?, ?)`,
			[]string{":channel_id", ":role_id"}).
			BindMap(map[string]interface{}{
				":channel_id": role.ChannelID,
				":role_id":    role.ID,
			}).ExecRelease(); err != nil {
			r.Log.Error("error with inserting default role: ", "error", err)
			return err
		}
	}

	return nil
}

func (r *RepositoryMessenger) SelectRoles(ctx context.Context, channelID gocql.UUID) ([]dto.Role, error) {
	selectRoles := r.Session.ContextQuery(
		ctx,
		`SELECT channel_id, id, name, color, permissions, is_mentionable, is_default, created_at, updated_at
		 FROM messenger_keyspace.channel_roles
		 WHERE channel_id=?`,
		[]string{":channel_id"}).
		BindMap(map[string]interface{}{":channel_id": channelID})

	var roles []dto.Role
	if err := selectRoles.SelectRelease(&roles); err != nil {
		r.Log.Error("error with selecting roles from channel: ", "error", err)
		return nil, err
	}
	return roles, nil
}

func (r *RepositoryMessenger) SelectRoleName(ctx context.Context, roleID, channelID gocql.UUID) (string, error) {
	selectRole := r.Session.ContextQuery(
		ctx,
		`SELECT name FROM messenger_keyspace.channel_roles WHERE channel_id=? AND id=?`,
		[]string{":channel_id", ":id"}).
		BindMap(map[string]interface{}{
			":channel_id": channelID,
			":id":         roleID,
		})

	var name string
	if err := selectRole.Scan(&name); err != nil {
		r.Log.Error("error with selecting role name: ", "error", err)
		return "", err
	}
	return name, nil
}

func (r *RepositoryMessenger) SelectMemberIDsByRoleID(ctx context.Context, channelID, roleID gocql.UUID) ([]gocql.UUID, error) {
	query := r.Session.ContextQuery(
		ctx,
		`SELECT user_id FROM messenger_keyspace.channel_members_by_role
		 WHERE channel_id=? AND role_id=?`,
		[]string{":channel_id", ":role_id"}).
		BindMap(map[string]interface{}{
			":channel_id": channelID,
			":role_id":    roleID,
		})

	var userIDs []gocql.UUID
	if err := query.SelectRelease(&userIDs); err != nil {
		r.Log.Error("error with selecting user ids by role id: ", "error", err)
		return nil, err
	}
	return userIDs, nil
}

func (r *RepositoryMessenger) UpdateRole(ctx context.Context, role dto.UpdateRole) (dto.Role, error) {
	now := time.Now()

	updateRole := r.Session.ContextQuery(
		ctx,
		`
		UPDATE messenger_keyspace.channel_roles
		SET name=?, color=?, permissions=?, is_mentionable=?, is_default=?, updated_at=?
		WHERE channel_id=? AND id=?
		`, []string{
			":name", ":color", ":permissions", ":is_mentionable", ":is_default", ":updated_at",
			":channel_id", ":id",
		}).
		BindMap(map[string]interface{}{
			":name":           role.Name,
			":color":          role.Color,
			":permissions":    role.Permissions,
			":is_mentionable": role.IsMentionable,
			":is_default":     role.IsDefault,
			":updated_at":     now,
			":channel_id":     role.ChannelID,
			":id":             role.ID,
		})

	if err := updateRole.ExecRelease(); err != nil {
		r.Log.Error("error with updating role from channel: ", "error", err)
		return dto.Role{}, err
	}

	if role.IsDefault {
		if err := r.Session.ContextQuery(
			ctx,
			`INSERT INTO messenger_keyspace.default_role_by_channel (channel_id, role_id) VALUES (?, ?)`,
			[]string{":channel_id", ":role_id"}).
			BindMap(map[string]interface{}{
				":channel_id": role.ChannelID,
				":role_id":    role.ID,
			}).ExecRelease(); err != nil {
			r.Log.Error("error with updating default role: ", "error", err)
			return dto.Role{}, err
		}
	}

	return dto.Role{
		ID:            role.ID,
		ChannelID:     role.ChannelID,
		Name:          role.Name,
		Color:         role.Color,
		Permissions:   role.Permissions,
		IsMentionable: role.IsMentionable,
		IsDefault:     role.IsDefault,
		UpdatedAt:     now,
	}, nil
}

func (r *RepositoryMessenger) SelectEveryoneRoleID(ctx context.Context, channelID gocql.UUID) (gocql.UUID, error) {
	query := r.Session.ContextQuery(
		ctx,
		`SELECT role_id FROM messenger_keyspace.default_role_by_channel WHERE channel_id=?`,
		[]string{":channel_id"}).
		BindMap(map[string]interface{}{":channel_id": channelID})

	var roleID gocql.UUID
	if err := query.Scan(&roleID); err != nil {
		r.Log.Error("error with selecting default role id: ", "error", err)
		return gocql.UUID{}, err
	}
	return roleID, nil
}

func (r *RepositoryMessenger) UpdateChannelMemberRole(ctx context.Context, channelID, userID, roleID gocql.UUID) error {
	oldRoleID, err := r.getMemberRoleID(ctx, channelID, userID)
	if err != nil {
		return err
	}

	if err := r.Session.ContextQuery(
		ctx,
		`UPDATE messenger_keyspace.channel_members SET role_id=? WHERE channel_id=? AND user_id=?`,
		[]string{":role_id", ":channel_id", ":user_id"}).
		BindMap(map[string]interface{}{
			":role_id":    roleID,
			":channel_id": channelID,
			":user_id":    userID,
		}).ExecRelease(); err != nil {
		r.Log.Error("error with updating user role: ", "error", err)
		return err
	}

	if oldRoleID != (gocql.UUID{}) {
		if err := r.Session.ContextQuery(
			ctx,
			`DELETE FROM messenger_keyspace.channel_members_by_role WHERE channel_id=? AND role_id=? AND user_id=?`,
			[]string{":channel_id", ":role_id", ":user_id"}).
			BindMap(map[string]interface{}{
				":channel_id": channelID,
				":role_id":    oldRoleID,
				":user_id":    userID,
			}).ExecRelease(); err != nil {
			r.Log.Error("error with deleting old member role: ", "error", err)
			return err
		}
	}

	if err := r.Session.ContextQuery(
		ctx,
		`INSERT INTO messenger_keyspace.channel_members_by_role (channel_id, role_id, user_id) VALUES (?, ?, ?)`,
		[]string{":channel_id", ":role_id", ":user_id"}).
		BindMap(map[string]interface{}{
			":channel_id": channelID,
			":role_id":    roleID,
			":user_id":    userID,
		}).ExecRelease(); err != nil {
		r.Log.Error("error with inserting member role: ", "error", err)
		return err
	}

	return nil
}

func (r *RepositoryMessenger) UpdateChannelMembersRole(ctx context.Context, channelID, roleID gocql.UUID, userIDs []gocql.UUID) error {
	if len(userIDs) == 0 {
		return nil
	}

	type pair struct {
		userID    gocql.UUID
		oldRoleID gocql.UUID
	}
	pairs := make([]pair, 0, len(userIDs))
	for _, uid := range userIDs {
		old, err := r.getMemberRoleID(ctx, channelID, uid)
		if err != nil {
			return err
		}
		pairs = append(pairs, pair{userID: uid, oldRoleID: old})
	}

	batch := r.Session.NewBatch(gocql.LoggedBatch)
	for _, p := range pairs {
		batch.Query(
			`UPDATE messenger_keyspace.channel_members SET role_id=? WHERE channel_id=? AND user_id=?`,
			roleID, channelID, p.userID,
		)
		if p.oldRoleID != (gocql.UUID{}) {
			batch.Query(
				`DELETE FROM messenger_keyspace.channel_members_by_role WHERE channel_id=? AND role_id=? AND user_id=?`,
				channelID, p.oldRoleID, p.userID,
			)
		}
		batch.Query(
			`INSERT INTO messenger_keyspace.channel_members_by_role (channel_id, role_id, user_id) VALUES (?, ?, ?)`,
			channelID, roleID, p.userID,
		)
	}

	return r.Session.ExecuteBatch(batch.WithContext(ctx))
}

func (r *RepositoryMessenger) DeleteChannelRoleByID(ctx context.Context, roleID, channelID gocql.UUID) error {
	deleteRole := r.Session.ContextQuery(
		ctx,
		`DELETE FROM messenger_keyspace.channel_roles WHERE channel_id=? AND id=?`,
		[]string{":channel_id", ":id"}).
		BindMap(map[string]interface{}{
			":channel_id": channelID,
			":id":         roleID,
		})

	if err := deleteRole.ExecRelease(); err != nil {
		r.Log.Error("error with deleting role: ", "error", err)
		return err
	}

	if err := r.Session.ContextQuery(
		ctx,
		`DELETE FROM messenger_keyspace.default_role_by_channel WHERE channel_id=?`,
		[]string{":channel_id"}).
		BindMap(map[string]interface{}{":channel_id": channelID}).
		ExecRelease(); err != nil {
		r.Log.Error("error with deleting default role: ", "error", err)
		return err
	}

	if err := r.Session.ContextQuery(
		ctx,
		`DELETE FROM messenger_keyspace.channel_members_by_role WHERE channel_id=? AND role_id=?`,
		[]string{":channel_id", ":role_id"}).
		BindMap(map[string]interface{}{
			":channel_id": channelID,
			":role_id":    roleID,
		}).ExecRelease(); err != nil {
		r.Log.Error("error with deleting members by role: ", "error", err)
		return err
	}

	return nil
}
