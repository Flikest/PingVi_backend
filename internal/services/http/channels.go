package servicehttp

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"time"

	pb "github.com/Flikest/PingVi_backend/gen/go/user_info"
	"github.com/Flikest/PingVi_backend/internal/delivery/dto"
	systemmessage "github.com/Flikest/PingVi_backend/pkg/system_message"
	"github.com/Flikest/PingVi_backend/pkg/tokens"
	"github.com/gin-gonic/gin"
	"github.com/gocql/gocql"
	"github.com/google/uuid"
)

// CreateChannel godoc
//
//	@Summary		Create a new channel
//	@Description	Creates a new channel with the authenticated user as owner. Automatically creates owner role, @everyone role, general topic and directory.
//	@Description	- Channel types: public (anyone can join) or private (invite only)
//	@Description	- Owner gets full permissions (111111)
//	@Description	- System messages will be sent to the channel
//	@Tags			messenger-channels
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			Authorization	header		string						true	"Bearer JWT token"		example("Bearer eyJhbGciOiJIUzI1NiIs...")
//	@Param			request			body		dto.CreateChannelRequest	true	"Channel creation data"	example({"name":"Gaming","description":"Channel for gamers","icon_url":"https://example.com/icon.png","is_public":true})
//	@Success		201				{object}	dto.Channel					"Created channel"
//	@Failure		400				{object}	map[string]interface{}		"Invalid request body or JWT"	example({"error":"invalid body"})
//	@Failure		500				{object}	map[string]interface{}		"Internal server error"			example({"error":"failed to insert channel"})
//	@Router			/channels [post]
func (s *ServiceMessenger) CreateChannel(ctx *gin.Context) {
	payload, err := tokens.Verify(ctx.Request.Header.Get("Authorization"), []byte(os.Getenv("JWT_SECRET")))
	if err != nil {
		s.Log.Error("error with verify jwt user token: ", "error", err)
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	userID, err := gocql.ParseUUID(payload.ID.String())
	if err != nil {
		s.Log.Error("error with parsing jwt token from header: ", "error", err)
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var body dto.CreateChannelRequest
	if err := ctx.BindJSON(&body); err != nil {
		s.Log.Error("invalid body: ", "error", err)
		ctx.JSON(http.StatusBadRequest, err)
		return
	}

	channelID, err := gocql.RandomUUID()
	if err != nil {
		s.Log.Error("error with generating channel id: ", "error", err)
		ctx.JSON(http.StatusInternalServerError, err)
		return
	}

	ownerRoleID, err := gocql.RandomUUID()
	if err != nil {
		s.Log.Error("error with generating role id: ", "error", err)
		ctx.JSON(http.StatusInternalServerError, err)
		return
	}

	now := time.Now()

	channel := dto.Channel{
		ID:          channelID,
		Name:        body.Name,
		Description: body.Description,
		OwnerID:     userID,
		IconURLs:    body.IconURLs,
		IsPublic:    body.IsPublic,
		CreatedAt:   now,
	}

	if err := s.Repository.InsertChannel(ctx.Request.Context(), channel); err != nil {
		s.Log.Error("error with inserting channel: ", "error", err)
		ctx.JSON(http.StatusInternalServerError, err)
		return
	}

	ownerRole := dto.Role{
		ID:            ownerRoleID,
		ChannelID:     channelID,
		Name:          "@owner",
		Color:         "#FF0000",
		Permissions:   "1111111",
		IsMentionable: false,
		IsDefault:     false,
		CreatedAt:     now,
		UpdatedAt:     now,
	}

	if err := s.Repository.InsertChannelRole(ctx.Request.Context(), ownerRole); err != nil {
		s.Log.Error("error with inserting owner role in chat: ", "error", err)
		ctx.JSON(http.StatusInternalServerError, err)
		return
	}

	ownerMember := dto.ChannelMember{
		ChannelID: channelID,
		UserID:    userID,
		RoleID:    ownerRoleID,
		JoinedAt:  now,
	}

	if err := s.Repository.InsertChannelMember(ctx.Request.Context(), ownerMember); err != nil {
		s.Log.Error("error with inserting owner member: ", "error", err)
		ctx.JSON(http.StatusInternalServerError, err)
		return
	}

	response, err := s.Client.GetUserNameByID(ctx.Request.Context(), &pb.GetUserNameByIdRequest{
		UserId: userID.String(),
	})
	if err != nil {
		s.Log.Error("error with getting user name: ", "error", err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	directoryID, err := gocql.RandomUUID()
	if err != nil {
		s.Log.Error("error with creating directory id: ", "error", err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	_, err = s.Repository.CreateDirectory(ctx.Request.Context(), dto.CreateDirectory{
		UserID:    userID,
		ID:        directoryID,
		ChannelID: channelID,
		Name:      "general",
	})
	if err != nil {
		s.Log.Error("error with creating general directory: ", "error", err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	topic, err := s.Repository.CreateTopic(ctx.Request.Context(), dto.CreateTopic{
		UserID:      userID,
		ChannelId:   channelID,
		DirectoryID: directoryID,
		Name:        "general",
		TopicType:   "text",
		Position:    1,
		IsPrivate:   false,
	})
	if err != nil {
		s.Log.Error("error with creting general text topic: ", "error", err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	_, err = s.Repository.CreateTopic(ctx.Request.Context(), dto.CreateTopic{
		UserID:      userID,
		ChannelId:   channelID,
		DirectoryID: directoryID,
		Name:        "general",
		TopicType:   "voice",
		Position:    1,
		IsPrivate:   false,
	})
	if err != nil {
		s.Log.Error("error with creting general voice topic: ", "error", err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	s.MessengerHub.onSendAction(ctx.Request.Context(), "create_channel", dto.Message{
		ChannelID: channelID,
		ChatID:    topic.ID,
	})

	s.MessengerHub.onSendMessage(ctx.Request.Context(), dto.AddMessage{
		ChannelID: channelID,
		ChatID:    topic.ID,
		SenderID:  gocql.UUID{},
		Message:   systemmessage.SystemMessage(fmt.Sprintf("User %s create this channel", response.GetName())),
		IsSystem:  true,
	})

	ctx.JSON(http.StatusCreated, channel)
}

// JoinChannel godoc
//
//	@Summary		Join a channel
//	@Description	Allows a user to join a public channel. Assigns the @everyone role to the user.
//	@Description	- User must be authenticated
//	@Description	- Only public channels can be joined directly
//	@Description	- System message will be sent to the channel
//	@Tags			messenger-channels
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			Authorization	header		string					true					"Bearer JWT token"	example("Bearer eyJhbGciOiJIUzI1NiIs...")
//	@Param			channel_id		path		string					true					"Channel ID"		example("123e4567-e89b-12d3-a456-426614174000")
//	@Success		200				{object}	map[string]interface{}	"Channel ID"			example({"channel_id":"123e4567-e89b-12d3-a456-426614174000"})
//	@Failure		400				{object}	map[string]interface{}	"Invalid channel ID"	example({"error":"invalid channel id"})
//	@Failure		500				{object}	map[string]interface{}	"Internal server error"	example({"error":"failed to join channel"})
//	@Router			/channels/join/{channel_id} [get]
func (s *ServiceMessenger) JoinChannel(ctx *gin.Context) {
	payload, err := tokens.Verify(ctx.Request.Header.Get("Authorization"), []byte(os.Getenv("JWT_SECRET")))
	if err != nil {
		s.Log.Error("error with verify jwt user token: ", "error", err)
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	userID, err := gocql.ParseUUID(payload.ID.String())
	if err != nil {
		s.Log.Error("error with parsing jwt token from header: ", "error", err)
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	channelID, err := gocql.ParseUUID(ctx.Param("channel_id"))
	if err != nil {
		s.Log.Error("error with parsing user id uuid: ", "error", err)
		ctx.JSON(http.StatusBadRequest, err)
		return
	}

	everyoneRoleID, err := s.Repository.SelectEveryoneRoleID(ctx.Request.Context(), channelID)
	if err != nil {
		s.Log.Error("error with selecting everyone role id: ", "error", err)
		ctx.JSON(http.StatusInternalServerError, err)
		return
	}

	member := dto.ChannelMember{
		ChannelID: channelID,
		UserID:    userID,
		RoleID:    everyoneRoleID,
		JoinedAt:  time.Now(),
	}

	if err := s.Repository.InsertChannelMember(ctx.Request.Context(), member); err != nil {
		s.Log.Error("error with inserting member: ", "error", err)
		ctx.JSON(http.StatusInternalServerError, err)
		return
	}

	response, err := s.Client.GetUserNameByID(ctx.Request.Context(), &pb.GetUserNameByIdRequest{
		UserId: userID.String(),
	})
	if err != nil {
		s.Log.Error("error with getting user name: ", "error", err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	generalID, err := s.Repository.SelectGeneralTextTopicID(ctx.Request.Context(), channelID)
	if err != nil {
		s.Log.Error("error with selecting heneral text topic by channel id: ", "error", err)
	}

	s.MessengerHub.onSendAction(ctx.Request.Context(), "join_channel", dto.Message{
		ChannelID: channelID,
		ChatID:    generalID,
		SenderID:  userID,
	})

	s.MessengerHub.onSendMessage(ctx.Request.Context(), dto.AddMessage{
		ChannelID: channelID,
		ChatID:    generalID,
		SenderID:  gocql.UUID{},
		Message:   systemmessage.SystemMessage(fmt.Sprintf("User %s joined the channel", response.GetName())),
		IsSystem:  true,
	})

	ctx.JSON(http.StatusOK, channelID)
}

// KickChannelMember godoc
//
//	@Summary		Kick member from channel
//	@Description	Removes a member from the channel. Requires 'manage_roles' permission (permission[0] == '1').
//	@Description	- Only users with manage_roles permission can kick members
//	@Description	- System message will be sent to the channel
//	@Tags			messenger-channels
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			Authorization	header		string							true						"Bearer JWT token"	example("Bearer eyJhbGciOiJIUzI1NiIs...")
//	@Param			request			body		dto.CickChannelMemberRequest	true						"Kick request data"	example({"channel_id":"123e4567-e89b-12d3-a456-426614174000","kicked_member_id":"987fcdeb-51d2-12d3-a456-426614174000"})
//	@Success		200				{object}	map[string]interface{}			"Kicked member ID"			example({"kicked_member_id":"987fcdeb-51d2-12d3-a456-426614174000"})
//	@Failure		400				{object}	map[string]interface{}			"Invalid request"			example({"error":"invalid body"})
//	@Failure		403				{object}	map[string]interface{}			"Insufficient permissions"	example({"error":"the user does not have enough rights"})
//	@Failure		500				{object}	map[string]interface{}			"Internal server error"		example({"error":"failed to kick member"})
//	@Router			/channels/kick [post]
func (s *ServiceMessenger) KickChannelMember(ctx *gin.Context) {
	payload, err := tokens.Verify(ctx.Request.Header.Get("Authorization"), []byte(os.Getenv("JWT_SECRET")))
	if err != nil {
		s.Log.Error("error with verify jwt user token: ", "error", err)
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	userID, err := gocql.ParseUUID(payload.ID.String())
	if err != nil {
		s.Log.Error("error with parsing jwt token from header: ", "error", err)
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var bodyRequest dto.KickChannelMemberRequest
	if err := ctx.BindJSON(&bodyRequest); err != nil {
		s.Log.Error("invalid body: ", "error", err)
		ctx.JSON(http.StatusBadRequest, err)
		return
	}

	permission, err := s.Repository.SelectPermissions(ctx.Request.Context(), userID, bodyRequest.ChannelID)
	if err != nil {
		s.Log.Error("error with selecting user permission from channel: ", "error", err)
		ctx.JSON(http.StatusInternalServerError, err)
		return
	}

	if permission[0] != '1' {
		s.Log.Error("the user does not have enough rights")
		ctx.JSON(http.StatusForbidden, errors.New("the user does not have enough rights"))
		return
	}

	if err := s.Repository.DeleteChannelMemberByUserID(ctx.Request.Context(), bodyRequest.ChannelID, bodyRequest.KickedMemberID); err != nil {
		s.Log.Error("error with deleting member from channel: ", "error", err)
		ctx.JSON(http.StatusInternalServerError, err)
		return
	}

	response, err := s.Client.GetUserNameByID(ctx.Request.Context(), &pb.GetUserNameByIdRequest{
		UserId: userID.String(),
	})
	if err != nil {
		s.Log.Error("error with getting user name: ", "error", err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	generalID, err := s.Repository.SelectGeneralTextTopicID(ctx.Request.Context(), bodyRequest.ChannelID)
	if err != nil {
		s.Log.Error("error with selecting heneral text topic by channel id: ", "error", err)
	}

	s.MessengerHub.onSendAction(ctx.Request.Context(), "kick_channel", dto.Message{
		ChannelID: bodyRequest.ChannelID,
		ChatID:    generalID,
		SenderID:  bodyRequest.KickedMemberID,
	})

	s.MessengerHub.onSendMessage(ctx.Request.Context(), dto.AddMessage{
		ChatID:   bodyRequest.ChannelID,
		SenderID: gocql.UUID{},
		Message:  systemmessage.SystemMessage(fmt.Sprintf("User %s was kicked from the channel", response.GetName())),
		IsSystem: true,
	})

	ctx.JSON(http.StatusOK, bodyRequest.KickedMemberID)
}

// LeaveFromChannel godoc
//
//	@Summary		Leave a channel
//	@Description	Allows a user to leave a channel. If the user is the owner and has delete_channel permission, the channel and all its data will be deleted.
//	@Description	- Owner deletion: Removes all roles, topics, members and the channel itself
//	@Description	- Regular member: Simply removes the member from the channel
//	@Description	- System message will be sent to the channel
//	@Tags			messenger-channels
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			Authorization	header		string					true						"Bearer JWT token"	example("Bearer eyJhbGciOiJIUzI1NiIs...")
//	@Param			channel_id		path		string					true						"Channel ID"		example("123e4567-e89b-12d3-a456-426614174000")
//	@Success		200				{object}	map[string]interface{}	"Channel ID"				example({"channel_id":"123e4567-e89b-12d3-a456-426614174000"})
//	@Failure		400				{object}	map[string]interface{}	"Invalid channel ID"		example({"error":"invalid channel id"})
//	@Failure		403				{object}	map[string]interface{}	"Insufficient permissions"	example({"error":"the user does not have enough rights"})
//	@Failure		500				{object}	map[string]interface{}	"Internal server error"		example({"error":"failed to leave channel"})
//	@Router			/channels/leave/{channel_id} [get]
func (s *ServiceMessenger) LeaveFromChannel(ctx *gin.Context) {
	channelID, err := gocql.ParseUUID(ctx.Param("channel_id"))
	if err != nil {
		s.Log.Error("error with parsing user id uuid: ", "error", err)
		ctx.JSON(http.StatusBadRequest, err)
		return
	}

	payload, err := tokens.Verify(ctx.Request.Header.Get("Authorization"), []byte(os.Getenv("JWT_SECRET")))
	if err != nil {
		s.Log.Error("error with verify jwt user token: ", "error", err)
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	userID, err := gocql.ParseUUID(payload.ID.String())
	if err != nil {
		s.Log.Error("error with parsing jwt token from header: ", "error", err)
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	ownerID, err := s.Repository.SelectChannelOwnerID(ctx.Request.Context(), channelID)
	if err != nil {
		s.Log.Error("error with selecting owner id: ", "error", err)
		ctx.JSON(http.StatusInternalServerError, err.Error())
		return
	}

	if ownerID == userID {
		permissions, err := s.Repository.SelectPermissions(ctx.Request.Context(), userID, channelID)
		if err != nil {
			s.Log.Error("error with selecting user permissions from channel: ", "error", err)
			ctx.JSON(http.StatusInternalServerError, err)
			return
		}

		if permissions[2] != '1' {
			s.Log.Error("the user does not have enough rights")
			ctx.JSON(http.StatusForbidden, errors.New("the user does not have enough rights"))
			return
		}

		if err := s.Repository.DeleteChannelRolesByChannelID(ctx.Request.Context(), channelID); err != nil {
			s.Log.Error("error with deleting roles from chat: ", "error", err)
			ctx.JSON(http.StatusInternalServerError, err)
			return
		}

		if err := s.Repository.DeleteChannelTopicsByChannelID(ctx.Request.Context(), channelID); err != nil {
			s.Log.Error("error with deleting topics from channel: ", "error", err)
			ctx.JSON(http.StatusInternalServerError, err)
			return
		}

		if err := s.Repository.DeleteChannelMembersByChannelID(ctx.Request.Context(), channelID); err != nil {
			s.Log.Error("error with deleting members from chat: ", "error", err)
			ctx.JSON(http.StatusInternalServerError, err)
			return
		}

		if err := s.Repository.DeleteChannelByID(ctx.Request.Context(), channelID); err != nil {
			s.Log.Error("error with deleting channel: ", "error", err)
			ctx.JSON(http.StatusInternalServerError, err)
			return
		}

		channelName, err := s.Repository.SelectChannelNameByID(ctx.Request.Context(), channelID)
		if err != nil {
			s.Log.Error("error with selecting channel name: ", "error", err)
			ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		generalID, err := s.Repository.SelectGeneralTextTopicID(ctx.Request.Context(), channelID)
		if err != nil {
			s.Log.Error("error with selecting heneral text topic by channel id: ", "error", err)
		}

		s.MessengerHub.onSendAction(ctx.Request.Context(), "delete_channel", dto.Message{
			ChannelID: channelID,
			ChatID:    generalID,
		})

		s.MessengerHub.onSendMessage(ctx.Request.Context(), dto.AddMessage{
			ChannelID: channelID,
			ChatID:    channelID,
			SenderID:  gocql.UUID{},
			Message:   systemmessage.SystemMessage(fmt.Sprintf("channel %s was deleted", channelName)),
			IsSystem:  true,
		})

		ctx.JSON(http.StatusOK, channelID)
		return
	}

	if err := s.Repository.DeleteChannelMemberByUserID(ctx.Request.Context(), channelID, userID); err != nil {
		s.Log.Error("error with delete channel member: ", "error", err)
		ctx.JSON(http.StatusInternalServerError, err.Error())
		return
	}

	response, err := s.Client.GetUserNameByID(ctx.Request.Context(), &pb.GetUserNameByIdRequest{
		UserId: userID.String(),
	})
	if err != nil {
		s.Log.Error("error with getting user name: ", "error", err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	generalID, err := s.Repository.SelectGeneralTextTopicID(ctx.Request.Context(), channelID)
	if err != nil {
		s.Log.Error("error with selecting heneral text topic by channel id: ", "error", err)
	}

	s.MessengerHub.onSendAction(ctx.Request.Context(), "leave_channel", dto.Message{
		ChannelID: generalID,
		ChatID:    channelID,
		SenderID:  userID,
	})

	s.MessengerHub.onSendMessage(ctx.Request.Context(), dto.AddMessage{
		ChannelID: generalID,
		ChatID:    channelID,
		SenderID:  userID,
		Message:   systemmessage.SystemMessage(fmt.Sprintf("User %s has left the channel", response.GetName())),
		IsSystem:  true,
	})

	ctx.JSON(http.StatusOK, channelID)
}

// GetChannels godoc
//
//	@Summary		Get user's channels
//	@Description	Retrieves all channels that the authenticated user is a member of.
//	@Tags			messenger-channels
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			Authorization	header		string					true	"Bearer JWT token"	example("Bearer eyJhbGciOiJIUzI1NiIs...")
//	@Param			user_id			path		string					true	"User ID"			example("123e4567-e89b-12d3-a456-426614174000")
//	@Success		200				{array}		dto.Channel				"List of channels"
//	@Failure		400				{object}	map[string]interface{}	"Invalid user ID"		example({"error":"invalid user id"})
//	@Failure		500				{object}	map[string]interface{}	"Internal server error"	example({"error":"failed to get channels"})
//	@Router			/channels/{user_id} [get]
func (s *ServiceMessenger) GetChannels(ctx *gin.Context) {
	payload, err := tokens.Verify(ctx.Request.Header.Get("Authorization"), []byte(os.Getenv("JWT_SECRET")))
	if err != nil {
		s.Log.Error("error with verify jwt user token: ", "error", err)
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	userID, err := uuid.Parse(payload.ID.String())
	if err != nil {
		s.Log.Error("error with parsing jwt token from header: ", "error", err)
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	selectMembers := s.Repository.Session.ContextQuery(
		ctx.Request.Context(),
		`SELECT channel_id FROM messenger_keyspace.channel_members WHERE user_id IN ?`,
		[]string{":user_id"}).
		BindMap(map[string]interface{}{
			":user_id": userID,
		})

	var userIDs []string
	if err := selectMembers.SelectRelease(&userIDs); err != nil {
		s.Log.Error("error with selecting members by id: ", "error", err)
		ctx.JSON(http.StatusInternalServerError, err)
		return
	}

	query := s.Repository.Session.Query(
		`SELECT * FROM messenger_keyspace.channels WHERE id=?`,
		[]string{":id"}).
		BindMap(map[string]interface{}{
			":id": userIDs,
		})

	var channels []dto.Channel
	if err := query.SelectRelease(&channels); err != nil {
		s.Log.Error("error with selecting channels: ", "error", err)
		ctx.JSON(http.StatusInternalServerError, err)
		return
	}

	ctx.JSON(http.StatusOK, channels)
}

func (s *ServiceMessenger) GetChannelMembers(ctx *gin.Context) {
	channelID, err := gocql.ParseUUID(ctx.Param("channel_id"))
	if err != nil {
		s.Log.Error("error with parsing channel id uuid: ", "error", err)
		ctx.JSON(http.StatusBadRequest, err)
		return
	}

	members, err := s.Repository.SelectChannelMembers(ctx.Request.Context(), channelID)
	if err != nil {
		s.Log.Error("error with selecting channel members: ", "error", err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	memberIDs := make([]string, 0, len(members))
	for _, member := range members {
		memberIDs = append(memberIDs, member.UserID.String())
	}

	usersResp, err := s.Client.GetUsersByIds(ctx.Request.Context(), &pb.GetUserByIDRequest{UserIds: memberIDs})
	if err != nil {
		s.Log.Error("error with selecting members info: ", "error", err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	usersByID := make(map[string]dto.User, len(usersResp.Users))
	for _, u := range usersResp.Users {
		userID, err := uuid.Parse(u.Id)
		if err != nil {
			s.Log.Error("error with parse uuid userID: ", "error", err)
			ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		usersByID[u.Id] = dto.User{ID: userID, Name: u.Name, Avatar: u.Avatar}
	}

	for i := range members {
		if u, ok := usersByID[members[i].UserID.String()]; ok {
			members[i].Nickname = u.Name
			members[i].Avatar = u.Avatar[0]
		}
	}

	ctx.JSON(http.StatusOK, members)
}

func (s *ServiceMessenger) UpdateChannelMember(ctx *gin.Context) {
	payload, err := tokens.Verify(ctx.Request.Header.Get("Authorization"), []byte(os.Getenv("JWT_SECRET")))
	if err != nil {
		s.Log.Error("error with verify jwt user token: ", "error", err)
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	userID, err := gocql.ParseUUID(payload.ID.String())
	if err != nil {
		s.Log.Error("error with parsing jwt token from header: ", "error", err)
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var bodyRequest dto.ChannelMember
	if err := ctx.BindJSON(&bodyRequest); err != nil {
		s.Log.Error("invalid body: ", "error", err)
		ctx.JSON(http.StatusBadRequest, err)
		return
	}

	bodyRequest.UserID = userID

	if s.Repository.UpdateChannelMember(ctx.Request.Context(), bodyRequest); err != nil {
		s.Log.Error("error with updating channel member: ", "error", err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(http.StatusOK, bodyRequest)
}

// UpdateChannel godoc
//
//	@Summary		Update channel information
//	@Description	Updates channel details. Requires 'manage_channel' permission (permission[2] == '1').
//	@Description	- Can update: name, description, icon, visibility
//	@Description	- System message will be sent to the channel
//	@Tags			messenger-channels
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			Authorization	header		string						true	"Bearer JWT token"		example("Bearer eyJhbGciOiJIUzI1NiIs...")
//	@Param			request			body		dto.UpdateChannelRequest	true	"Channel update data"	example({"id":"123e4567-e89b-12d3-a456-426614174000","name":"New Name","description":"New description","icon_url":"https://example.com/new-icon.png","is_public":false})
//	@Success		200				{object}	dto.Channel					"Updated channel"
//	@Failure		400				{object}	map[string]interface{}		"Invalid request"			example({"error":"invalid body"})
//	@Failure		403				{object}	map[string]interface{}		"Insufficient permissions"	example({"error":"the user does not have enough rights"})
//	@Failure		500				{object}	map[string]interface{}		"Internal server error"		example({"error":"failed to update channel"})
//	@Router			/channels [put]
func (s *ServiceMessenger) UpdateChannel(ctx *gin.Context) {
	payload, err := tokens.Verify(ctx.Request.Header.Get("Authorization"), []byte(os.Getenv("JWT_SECRET")))
	if err != nil {
		s.Log.Error("error with verify jwt user token: ", "error", err)
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	userID, err := gocql.ParseUUID(payload.ID.String())
	if err != nil {
		s.Log.Error("error with parsing jwt token from header: ", "error", err)
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var body dto.UpdateChannelRequest
	if err := ctx.BindJSON(&body); err != nil {
		s.Log.Error("invalid body: ", "error", err)
		ctx.JSON(http.StatusBadRequest, err)
		return
	}

	permissions, err := s.Repository.SelectPermissions(ctx.Request.Context(), userID, body.ID)
	if err != nil {
		s.Log.Error("error with selecting user permissions from channel: ", "error", err)
		ctx.JSON(http.StatusInternalServerError, err)
		return
	}

	if permissions[2] != '1' {
		s.Log.Error("the user does not have enough rights")
		ctx.JSON(http.StatusForbidden, errors.New("the user does not have enough rights"))
		return
	}

	now := time.Now()

	channel := dto.Channel{
		ID:          body.ID,
		Name:        body.Name,
		Description: body.Description,
		OwnerID:     body.OwnerID,
		IconURLs:    body.IconURLs,
		IsPublic:    body.IsPublic,
		CreatedAt:   body.CreatedAt,
		UpdatedAt:   now,
	}

	if err := s.Repository.UpdateChannel(ctx.Request.Context(), channel); err != nil {
		s.Log.Error("error with updating channel: ", "error", err)
		ctx.JSON(http.StatusInternalServerError, err)
		return
	}

	response, err := s.Client.GetUserNameByID(ctx.Request.Context(), &pb.GetUserNameByIdRequest{
		UserId: userID.String(),
	})
	if err != nil {
		s.Log.Error("error with getting user name: ", "error", err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	generalID, err := s.Repository.SelectGeneralTextTopicID(ctx.Request.Context(), channel.ID)
	if err != nil {
		s.Log.Error("error with selecting heneral text topic by channel id: ", "error", err)
	}

	s.MessengerHub.onSendAction(ctx.Request.Context(), "update_channel", dto.Message{
		ChannelID: body.ID,
		ChatID:    generalID,
	})

	s.MessengerHub.onSendMessage(ctx.Request.Context(), dto.AddMessage{
		ChannelID: body.ID,
		ChatID:    generalID,
		SenderID:  gocql.UUID{},
		Message:   systemmessage.SystemMessage(fmt.Sprintf("User %s changed the channel", response.GetName())),
		IsSystem:  true,
	})

	ctx.JSON(http.StatusOK, channel)
}

// Deletechannel godoc
//
//	@Summary		Delete a channel
//	@Description	Permanently deletes a channel and all associated data. Requires 'manage_channel' permission (permission[2] == '1').
//	@Description	- Deletes: roles, topics, members, messages and the channel itself
//	@Description	- System message will be sent to the channel
//	@Tags			messenger-channels
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			Authorization	header		string						true						"Bearer JWT token"	example("Bearer eyJhbGciOiJIUzI1NiIs...")
//	@Param			request			body		dto.DeleteChannelRequest	true						"Channel ID"		example({"id":"123e4567-e89b-12d3-a456-426614174000"})
//	@Success		200				{object}	map[string]interface{}		"Channel ID"				example({"channel_id":"123e4567-e89b-12d3-a456-426614174000"})
//	@Failure		400				{object}	map[string]interface{}		"Invalid request"			example({"error":"invalid body"})
//	@Failure		403				{object}	map[string]interface{}		"Insufficient permissions"	example({"error":"the user does not have enough rights"})
//	@Failure		500				{object}	map[string]interface{}		"Internal server error"		example({"error":"failed to delete channel"})
//	@Router			/channels [delete]
func (s *ServiceMessenger) Deletechannel(ctx *gin.Context) {
	payload, err := tokens.Verify(ctx.Request.Header.Get("Authorization"), []byte(os.Getenv("JWT_SECRET")))
	if err != nil {
		s.Log.Error("error with verify jwt user token: ", "error", err)
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	userID, err := gocql.ParseUUID(payload.ID.String())
	if err != nil {
		s.Log.Error("error with parsing jwt token from header: ", "error", err)
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var body dto.DeleteChannelRequest
	if err := ctx.BindJSON(&body); err != nil {
		s.Log.Error("invalid body: ", "error", err)
		ctx.JSON(http.StatusBadRequest, err)
		return
	}

	permissions, err := s.Repository.SelectPermissions(ctx.Request.Context(), userID, body.ID)
	if err != nil {
		s.Log.Error("error with selecting user permissions from channel: ", "error", err)
		ctx.JSON(http.StatusInternalServerError, err)
		return
	}

	if permissions[2] != '1' {
		s.Log.Error("the user does not have enough rights")
		ctx.JSON(http.StatusForbidden, errors.New("the user does not have enough rights"))
		return
	}

	if err := s.Repository.DeleteChannelRolesByChannelID(ctx.Request.Context(), body.ID); err != nil {
		s.Log.Error("error with deleting roles from chat: ", "error", err)
		ctx.JSON(http.StatusInternalServerError, err)
		return
	}

	if err := s.Repository.DeleteChannelTopicsByChannelID(ctx.Request.Context(), body.ID); err != nil {
		s.Log.Error("error with deleting topics from channel: ", "error", err)
		ctx.JSON(http.StatusInternalServerError, err)
		return
	}

	if err := s.Repository.DeleteChannelMembersByChannelID(ctx.Request.Context(), body.ID); err != nil {
		s.Log.Error("error with deleting members from chat: ", "error", err)
		ctx.JSON(http.StatusInternalServerError, err)
		return
	}

	if err := s.Repository.DeleteChannelByID(ctx.Request.Context(), body.ID); err != nil {
		s.Log.Error("error with deleting channel: ", "error", err)
		ctx.JSON(http.StatusInternalServerError, err)
		return
	}

	generalID, err := s.Repository.SelectGeneralTextTopicID(ctx.Request.Context(), body.ID)
	if err != nil {
		s.Log.Error("error with selecting heneral text topic by channel id: ", "error", err)
	}

	s.MessengerHub.onSendAction(ctx.Request.Context(), "delete_channel", dto.Message{
		ChannelID: body.ID,
		ChatID:    generalID,
	})

	ctx.JSON(http.StatusOK, body.ID)
}
