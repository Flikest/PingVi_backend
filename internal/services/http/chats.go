package servicehttp

import (
	"fmt"
	"net/http"
	"os"
	"strings"

	"github.com/Flikest/PingVi_backend/gen/go/user_info"
	pb "github.com/Flikest/PingVi_backend/gen/go/user_info"
	"github.com/Flikest/PingVi_backend/internal/delivery/dto"
	"github.com/Flikest/PingVi_backend/pkg/tokens"
	"github.com/gin-gonic/gin"
	"github.com/gocql/gocql"
)

func (s ServiceMessenger) GetStartMyChats(ctx *gin.Context) {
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

	groups, err := s.Repository.SelectGroup(ctx.Request.Context(), userID)
	if err != nil {
		s.Log.Error("error with select groups from db: ", "error", err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	channels, err := s.Repository.SelectChannels(ctx.Request.Context(), userID)
	if err != nil {
		s.Log.Error("error with select channels from db: ", "error", err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	personalChats, err := s.Repository.SelectPersonalChats(ctx.Request.Context(), userID)
	if err != nil {
		s.Log.Error("error with select personal chats from db: ", "error", err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	communities := make([]dto.StartСommunitiesData, 0, len(groups)+len(channels)+len(personalChats))

	for _, group := range groups {
		lastMessage, err := s.Repository.SelectLastMessageByChatID(ctx.Request.Context(), group.ID)
		if err != nil {
			s.Log.Error("error with select last message by chat id: ", "error", err)
			ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		if lastMessage == nil {
			s.Log.Warn("no last message for group, using empty", "group_id", group.ID.String())
			lastMessage = &dto.Message{}
		}

		lastMessage.IsSystem = lastMessage.SenderID == gocql.UUID{}
		lastMessage.IsMy = lastMessage.SenderID == userID

		unread, err := s.Repository.SelectUnreadCountMessage(ctx.Request.Context(), userID, group.ID)
		if err != nil {
			s.Log.Error("error with select unread messages count: ", "error", err)
			ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		isMuted, err := s.Repository.IsGroupMuted(ctx.Request.Context(), group.ID, userID)
		if err != nil {
			s.Log.Error("error with select muted in group members: ", "error", err)
			ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		communities = append(communities, dto.StartСommunitiesData{
			Type:           "group",
			Communities:    group,
			LastMessage:    *lastMessage,
			SendedAt:       lastMessage.CreatedAt,
			IsBot:          false,
			IsMuted:        isMuted,
			UnreadMessages: int(unread),
		})
	}

	for _, channel := range channels {
		directorys, err := s.Repository.SelectAllDirectorys(ctx.Request.Context(), channel.ID)
		if err != nil {
			s.Log.Error("error with selecting channel directorys: ",
				"channel_id", channel.ID.String(), "error", err)
			ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		topics, err := s.Repository.SelectTopicsFromChannel(ctx.Request.Context(), channel.ID)
		if err != nil {
			s.Log.Error("error with selecting channel topics: ",
				"channel_id", channel.ID.String(), "error", err)
			ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		topicIDs := make([]gocql.UUID, 0, len(topics))
		for _, t := range topics {
			topicIDs = append(topicIDs, t.ID)
		}

		// FIX: guard на пустой список топиков — иначе IN () ломает CQL.
		var lastMessage *dto.Message
		if len(topicIDs) > 0 {
			lastMessage, err = s.Repository.SelectLastMessageByTopicIDs(ctx.Request.Context(), topicIDs)
			if err != nil {
				s.Log.Error("error with select last message by topic ids: ", "error", err)
				ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
		}
		if lastMessage == nil {
			s.Log.Warn("no last message for channel topics, using empty",
				"channel_id", channel.ID.String(),
				"topic_ids_count", len(topicIDs),
			)
			lastMessage = &dto.Message{}
		}

		if lastMessage.ChatID != (gocql.UUID{}) {
			channelID, err := s.Repository.SelectChannelIDByTopicID(ctx.Request.Context(), lastMessage.ChatID)
			if err != nil {
				s.Log.Error("error with selecting channel id by topic id", "error", err)
				lastMessage.ChannelID = channel.ID
			} else {
				lastMessage.ChannelID = channelID
			}
		} else {
			lastMessage.ChannelID = channel.ID
		}

		lastMessage.IsSystem = lastMessage.SenderID == gocql.UUID{}
		lastMessage.IsMy = lastMessage.SenderID == userID

		unread, err := s.Repository.SelectUnreadCountByTopicIDs(ctx.Request.Context(), userID, topicIDs)
		if err != nil {
			s.Log.Error("error with select unread count by topic ids: ", "error", err)
			ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		isMuted, err := s.Repository.IsChannelMuted(ctx.Request.Context(), channel.ID, userID)
		if err != nil {
			s.Log.Error("error with select muted in channel members: ", "error", err)
			ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		snapshotChannel := dto.SnapshotChannel{
			ID:          channel.ID,
			Name:        channel.Name,
			Description: channel.Description,
			Directorys:  directorys,
			Topics:      topics,
			OwnerID:     channel.OwnerID,
			IconURLs:    channel.IconURLs,
			IsPublic:    channel.IsPublic,
			CreatedAt:   channel.CreatedAt,
			UpdatedAt:   channel.UpdatedAt,
		}

		communities = append(communities, dto.StartСommunitiesData{
			Type:           "channel",
			Communities:    snapshotChannel,
			LastMessage:    *lastMessage,
			SendedAt:       lastMessage.CreatedAt,
			IsBot:          false,
			IsMuted:        isMuted,
			UnreadMessages: int(unread),
		})
	}

	type userInfo struct {
		Name   string
		Avatar string
	}
	userMap := make(map[string]userInfo, len(personalChats))

	if len(personalChats) > 0 {
		ids := make([]string, 0, len(personalChats))
		for _, pc := range personalChats {
			ids = append(ids, pc.UserID.String())
		}

		resp, err := s.Client.GetUsersByIds(ctx.Request.Context(), &user_info.GetUserByIDRequest{UserIds: ids})
		if err != nil {
			s.Log.Error("error with getting users by ids: ", "error", err)
			ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		for _, u := range resp.Users {
			avatar := ""
			if len(u.Avatar) > 0 {
				avatar = u.Avatar[0]
			}
			userMap[u.Id] = userInfo{Name: u.Name, Avatar: avatar}
		}
	}

	for _, pc := range personalChats {
		lastMessage, err := s.Repository.SelectLastMessageByChatID(ctx.Request.Context(), pc.ID)
		if err != nil {
			s.Log.Error("error with select last message by chat id: ", "error", err)
			ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		if lastMessage == nil {
			lastMessage = &dto.Message{}
		}

		lastMessage.IsSystem = lastMessage.SenderID == gocql.UUID{}
		lastMessage.IsMy = lastMessage.SenderID == userID

		unread, err := s.Repository.SelectUnreadCountMessage(ctx.Request.Context(), userID, pc.ID)
		if err != nil {
			s.Log.Error("error with select unread messages count: ", "error", err)
			ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		if u, ok := userMap[pc.UserID.String()]; ok {
			pc.Name = u.Name
			pc.Avatar = u.Avatar
		}

		communities = append(communities, dto.StartСommunitiesData{
			Type:           "personal_chat",
			Communities:    pc,
			LastMessage:    *lastMessage,
			SendedAt:       lastMessage.CreatedAt,
			IsBot:          false,
			IsMuted:        false,
			UnreadMessages: int(unread),
		})
	}

	ctx.JSON(http.StatusOK, communities)
}

// SearchCommunities godoc
//
//	@Summary		Search groups, channels and users
//	@Description	Searches public groups/channels, user's private groups/channels, and users by name.
//	@Tags			messenger-chats
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			Authorization	header		string						true	"Bearer JWT token"	example("Bearer eyJhbGciOiJIUzI1NiIs...")
//	@Param			q				query		string						true	"Search query (min 2 chars)"
//	@Success		200				{array}		dto.StartСommunitiesData	"List of found groups, channels and users"
//	@Failure		400				{object}	map[string]interface{}		"Invalid query or token"
//	@Failure		500				{object}	map[string]interface{}		"Internal server error"
//	@Router			/chats/search [get]
func (s *ServiceMessenger) SearchCommunities(ctx *gin.Context) {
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

	query := strings.TrimSpace(ctx.Query("q"))
	if len([]rune(query)) < 2 {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "search query must be at least 2 characters"})
		return
	}

	const searchLimit = 20

	foundCommunities, err := s.Repository.SearchCommunities(ctx.Request.Context(), userID, query, searchLimit)
	if err != nil {
		s.Log.Error("error searching communities: ", "error", err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	usersResp, err := s.Client.SearchUsers(ctx.Request.Context(), &pb.SearchUsersRequest{
		Query:         query,
		Limit:         searchLimit,
		ExcludeUserId: userID.String(),
	})
	if err != nil {
		s.Log.Error("error searching users via grpc: ", "error", err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	results := make([]dto.StartСommunitiesData, 0, len(foundCommunities)+len(usersResp.GetUsers()))

	for _, item := range foundCommunities {
		results = append(results, dto.StartСommunitiesData{
			Type:        item.Type,
			Communities: item,
			IsBot:       false,
		})
	}

	for _, u := range usersResp.GetUsers() {
		avatar := ""
		if len(u.Avatar) > 0 {
			avatar = u.Avatar[0]
		}

		results = append(results, dto.StartСommunitiesData{
			Type: "user",
			Communities: dto.SearchedUserItem{
				ID:     u.Id,
				Name:   u.Name,
				Avatar: avatar,
			},
			IsBot: false,
		})
	}

	fmt.Println(results)

	ctx.JSON(http.StatusOK, results)
}
