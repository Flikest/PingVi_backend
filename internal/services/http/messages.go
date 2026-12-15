package servicehttp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Flikest/PingVi_backend/gen/go/user_info"
	pbUserInfo "github.com/Flikest/PingVi_backend/gen/go/user_info"
	"github.com/Flikest/PingVi_backend/internal/delivery/dto"
	"github.com/Flikest/PingVi_backend/internal/delivery/inbound"
	rabbitmq "github.com/Flikest/PingVi_backend/internal/rabbit_mq"
	"github.com/Flikest/PingVi_backend/internal/repository"
	mimetype "github.com/Flikest/PingVi_backend/pkg/mime_type"
	"github.com/Flikest/PingVi_backend/pkg/tokens"
	"github.com/bwmarrin/snowflake"
	"github.com/gin-gonic/gin"
	"github.com/gocql/gocql"
	"github.com/gorilla/websocket"
	"github.com/redis/go-redis/v9"
)

const (
	defaultMessageLimit = 50
	maxMessageLimit     = 200
)

var (
	errNoParticipants        = errors.New("no participants found in group or channel")
	errInvalidDirection      = errors.New("direction must be 'older' or 'newer'")
	errInvalidCursor         = errors.New("cursor must be a valid int64")
	errMissingCursorForNewer = errors.New("cursor is required when direction=newer")
	errInvalidLimit          = errors.New("limit must be a positive integer")
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024 * 2,
	WriteBufferSize: 1024 * 2,
	CheckOrigin:     func(r *http.Request) bool { return true },
}

type Message struct {
	Operation string             `json:"operation"`
	Message   dto.Message        `json:"message"`
	Reaction  dto.Reaction       `json:"reaction"`
	Status    string             `json:"status"`
	Statuses  []dto.UserPresence `json:"statuses,omitempty"`
}

type Client struct {
	ID     string
	Conn   *websocket.Conn
	Send   chan Message
	ChatID string

	mu       sync.Mutex
	isClosed bool
}

func (c *Client) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.isClosed {
		return
	}
	c.isClosed = true
	c.Conn.Close()
	close(c.Send)
}

func (c *Client) Push(msg Message) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.isClosed {
		return false
	}

	fmt.Println(
		"broadcast: pushing",
		"client_id", msg.Message.ClientID,
		"msg_id", msg.Message.ID,
		"is_my", msg.Message.IsMy,
	)

	select {
	case c.Send <- msg:
		return true
	default:
		c.Conn.Close()
		return false
	}
}

func switchMessageByType(block dto.Block) string {
	switch block.Type {
	case "invest chart":
		return "invest chart 📈"
	case "math chart":
		return "math chart 📐"
	case "geo":
		return "geolocation 📍"
	case "voice":
		return "voice message 🎤"
	case "contact":
		return "contact 📱"
	case "file":
		return "file 📁"
	case "image":
		return "image 🖼️"
	case "video":
		return "video 📹"
	case "ring":
		return "ring message 📹"
	case "audio":
		return "audio 🔊"
	default:
		return block.Message
	}
}

func extractMessagePreview(rawJSON string) (string, error) {
	var blocks []dto.Block
	if err := json.Unmarshal([]byte(rawJSON), &blocks); err != nil {
		return "", err
	}
	if len(blocks) == 0 {
		return "", nil
	}

	var message string
	for index, value := range blocks {
		if index+1 != len(blocks) {
			message = message + switchMessageByType(value) + "\n\n"
		} else {
			message = message + switchMessageByType(value)
		}
	}

	return message, nil
}

type MessengerHub struct {
	Clients             map[string]*Client
	Redis               *redis.Client
	Producer            *rabbitmq.Producer
	RepositoryMessenger *repository.RepositoryMessenger
	Log                 *slog.Logger
	GrpcClient          pbUserInfo.UserInfoClient
	Node                *snowflake.Node

	mu sync.RWMutex
}

func NewMessengerHub(h *MessengerHub) *MessengerHub {
	return &MessengerHub{
		Clients:             h.Clients,
		Redis:               h.Redis,
		Producer:            h.Producer,
		RepositoryMessenger: h.RepositoryMessenger,
		Log:                 h.Log,
		GrpcClient:          h.GrpcClient,
		Node:                h.Node,
	}
}

func (h *MessengerHub) onConnect(ctx context.Context, client *Client, subscribeUsers []gocql.UUID) {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.Clients[client.ID] = client

	userID, err := gocql.ParseUUID(client.ID)
	if err == nil && h.Redis != nil {
		key := fmt.Sprintf(KeyUserOnline, userID)
		h.Redis.Set(ctx, key, time.Now().Unix(), OnlineTTL)

		for _, subUserID := range subscribeUsers {
			subKey := fmt.Sprintf(KeyUserSubs, userID)
			h.Redis.SAdd(ctx, subKey, subUserID.String())
		}

		go h.sendInitialStatuses(ctx, userID, client)
	}
}

func (h *MessengerHub) onDisconnect(ctx context.Context, userID string) {
	h.mu.Lock()
	client, exist := h.Clients[userID]
	if exist {
		delete(h.Clients, userID)
	}
	h.mu.Unlock()

	if h.Redis != nil && exist {
		userUUID, err := gocql.ParseUUID(userID)
		if err == nil {
			key := fmt.Sprintf(KeyUserOnline, userUUID)
			h.Redis.Del(ctx, key)
			h.publishUserStatus(ctx, userUUID)
		}
	}

	if exist {
		client.Close()
	}
}

func (h *MessengerHub) onSwitchChat(ctx context.Context, userID, swichedChatID gocql.UUID) {
	h.mu.Lock()
	defer h.mu.Unlock()

	client, exist := h.Clients[userID.String()]
	if exist {
		if client.ChatID != swichedChatID.String() {
			client.ChatID = swichedChatID.String()
		}
	}

	if h.Redis != nil && exist {
		key := fmt.Sprintf(KeyUserActiveChat, userID)
		h.Redis.Set(ctx, key, swichedChatID.String(), ActiveChatTTL)
		h.publishUserStatus(ctx, userID)
		go h.notifySubscribers(ctx, userID, "active_chat", swichedChatID)
	}
}

func (h *MessengerHub) onRead(ctx context.Context, r dto.ReadMessage) {
	r.At = time.Now()
	h.RepositoryMessenger.ReadMessage(ctx, r)
}

func (h *MessengerHub) onSendMessage(ctx context.Context, msg dto.AddMessage) {
	messageID := h.Node.Generate()

	channelID, err := h.RepositoryMessenger.SelectChannelIDByTopicID(ctx, msg.ChatID)
	if err != nil {
	}

	now := time.Now()
	message := dto.Message{
		ID:        messageID,
		ChannelID: channelID,
		ChatID:    msg.ChatID,
		SenderID:  msg.SenderID,
		Message:   msg.Message,
		IsSystem:  msg.IsSystem,
		ReplyToID: msg.ReplyToID,
		IsMy:      msg.IsMy,
		CreatedAt: now,
		UpdatedAt: &now,
		ClientID:  msg.ClientID,
	}

	if err := h.RepositoryMessenger.InsertMessage(ctx, message); err != nil {
		h.Log.Error("error with inserting message", "error", err)
		return
	}

	go h.broadcast(ctx, Message{
		Operation: "send",
		Message:   message,
	})
}

func (h *MessengerHub) onSendAction(ctx context.Context, action string, msg dto.Message) {
	now := time.Now()
	message := dto.Message{
		ID:        msg.ID,
		ChatID:    msg.ChatID,
		SenderID:  msg.SenderID,
		Message:   msg.Message,
		ReplyToID: msg.ReplyToID,
		CreatedAt: msg.CreatedAt,
		UpdatedAt: &now,
	}

	go h.broadcast(ctx, Message{
		Operation: action,
		Message:   message,
	})
}

func (h *MessengerHub) onUpdateMesage(ctx context.Context, msg dto.UpdateMessage) {
	now := time.Now()
	message := dto.Message{
		ID:        msg.ID,
		ChatID:    msg.ChatID,
		SenderID:  msg.UserID,
		Message:   msg.Message,
		ReplyToID: msg.ReplyToID,
		CreatedAt: msg.CreatedAt,
		UpdatedAt: &now,
	}

	if err := h.RepositoryMessenger.UpdateMessage(ctx, message); err != nil {
		h.Log.Error("error with updating message", "error", err)
		return
	}

	go h.broadcast(ctx, Message{
		Operation: "update",
		Message:   message,
	})
}

func (h *MessengerHub) onSendReaction(ctx context.Context, reaction dto.Reaction) {
	reactionID, err := gocql.RandomUUID()
	if err != nil {
		h.Log.Error("error with generate reaction id: ", "error", err)
	}

	reaction.ID = reactionID
	if err := h.RepositoryMessenger.InsertReaction(ctx, reaction); err != nil {
		h.Log.Error("error with set up reaction", "error", err)
		return
	}

	go h.broadcast(ctx, Message{
		Operation: "send_reaction",
		Message: dto.Message{
			ID:        reaction.MessageID,
			ChatID:    reaction.ChatID,
			SenderID:  reaction.UserID,
			CreatedAt: reaction.SendedAt,
		},
		Reaction: reaction,
	})
}

func (h *MessengerHub) onDeleteReaction(ctx context.Context, id, chatID, userID gocql.UUID, messageID snowflake.ID, reaction string) {
	if err := h.RepositoryMessenger.DeleteReaction(ctx, chatID, messageID, userID, reaction); err != nil {
		h.Log.Error("error with delete reaction", "error", err)
		return
	}

	go h.broadcast(ctx, Message{
		Operation: "delete_reaction",
		Message: dto.Message{
			ID:       messageID,
			ChatID:   chatID,
			SenderID: userID,
		},
	})
}

func (h *MessengerHub) onDeleteMessage(ctx context.Context, msg dto.DeleteMessage) {
	if err := h.RepositoryMessenger.DeleteMessage(ctx, msg.ID, msg.ChatID, msg.SenderID); err != nil {
		h.Log.Error("error with deleting message", "error", err)
		return
	}

	go h.broadcast(ctx, Message{
		Operation: "delete",
		Message: dto.Message{
			ID: msg.ID,
		},
	})
}

func (h *MessengerHub) broadcast(ctx context.Context, message Message) error {
	var (
		participantsGroup    []dto.GroupMember
		participantsChannel  []gocql.UUID
		errGroup, errChannel error

		groupInfo   dto.Group
		channelInfo dto.Channel
		topicName   string
	)

	h.Log.Info("broadcast: start",
		"chat_id", message.Message.ChatID.String(),
		"channel_id", message.Message.ChannelID.String(),
		"sender_id", message.Message.SenderID.String(),
		"message_id", message.Message.ID.String(),
	)

	rawPreviewText, err := extractMessagePreview(message.Message.Message)
	if err != nil {
		h.Log.Error("broadcast: extractMessagePreview failed", "error", err)
	}
	h.Log.Info("broadcast: preview extracted",
		"raw_preview_len", len(rawPreviewText),
	)

	isSendPushNotify := true
	var senderName, senderAvatar string

	if message.Message.SenderID == (gocql.UUID{}) {
		senderName = "system"
		h.Log.Info("broadcast: system message, skipping GetUsersByIds")
	} else {
		userIDs := []string{message.Message.SenderID.String()}
		h.Log.Info("broadcast: calling GetUsersByIds", "user_ids", userIDs)

		response, err := h.GrpcClient.GetUsersByIds(ctx, &pbUserInfo.GetUserByIDRequest{
			UserIds: userIDs,
		})
		h.Log.Info("broadcast: GetUsersByIds returned",
			"err", err,
			"response_nil", response == nil,
		)

		if err != nil || response == nil || len(response.GetUsers()) == 0 {
			h.Log.Error("broadcast: error with getting user by id",
				"error", err,
				"response_nil", response == nil,
			)
			isSendPushNotify = false
		} else {
			user := response.GetUsers()[0]
			senderName = user.GetName()
			if len(user.Avatar) > 0 {
				senderAvatar = user.GetAvatar()[0]
			}
			h.Log.Info("broadcast: sender resolved",
				"name", senderName,
				"avatar", senderAvatar,
			)
		}
	}

	var wg sync.WaitGroup
	wg.Add(2)

	go func() {
		defer wg.Done()
		h.Log.Info("broadcast: goroutine group: start")

		participantsGroup, errGroup = h.RepositoryMessenger.SelectAllMembersGroup(ctx, message.Message.ChatID)
		h.Log.Info("broadcast: goroutine group: SelectAllMembersGroup returned",
			"count", len(participantsGroup),
			"err", errGroup,
		)
		if errGroup != nil || len(participantsGroup) == 0 {
			return
		}

		group, err := h.RepositoryMessenger.SelectGroupByID(ctx, message.Message.ChatID)
		h.Log.Info("broadcast: goroutine group: SelectGroupByID returned",
			"err", err,
			"group_name", group.Name,
		)
		if err != nil {
			h.Log.Error("broadcast: failed to select group by id",
				"chatID", message.Message.ChatID,
				"error", err,
			)
			return
		}
		groupInfo = group
	}()

	go func() {
		defer wg.Done()
		h.Log.Info("broadcast: goroutine channel: start")

		targetChannelID := message.Message.ChatID

		participantsChannel, errChannel = h.RepositoryMessenger.SelectChannelMemberIds(ctx, targetChannelID)
		h.Log.Info("broadcast: goroutine channel: SelectChannelMemberIds (by chat_id) returned",
			"count", len(participantsChannel),
			"err", errChannel,
		)

		if errChannel != nil || len(participantsChannel) == 0 {
			resolvedID, err := h.RepositoryMessenger.SelectChannelIDByTopicID(ctx, message.Message.ChatID)
			h.Log.Info("broadcast: goroutine channel: SelectChannelIDByTopicID returned",
				"resolved_id", resolvedID.String(),
				"err", err,
			)
			if err != nil {
				h.Log.Warn("broadcast: failed to resolve channel by topic",
					"error", err,
					"topicID", message.Message.ChatID,
				)
				return
			}
			targetChannelID = resolvedID

			participantsChannel, errChannel = h.RepositoryMessenger.SelectChannelMemberIds(ctx, targetChannelID)
			h.Log.Info("broadcast: goroutine channel: SelectChannelMemberIds (by resolved channel_id) returned",
				"count", len(participantsChannel),
				"err", errChannel,
			)
			if errChannel != nil || len(participantsChannel) == 0 {
				return
			}

			if tName, err := h.RepositoryMessenger.SelectTopicName(ctx, message.Message.ChatID, message.Message.ChannelID); err == nil {
				topicName = tName
				h.Log.Info("broadcast: goroutine channel: SelectTopicName returned", "topic_name", topicName)
			} else {
				h.Log.Warn("broadcast: goroutine channel: SelectTopicName failed", "error", err)
			}
		}

		channel, err := h.RepositoryMessenger.SelectChannelByID(ctx, targetChannelID)
		h.Log.Info("broadcast: goroutine channel: SelectChannelByID returned",
			"err", err,
			"channel_name", channel.Name,
		)
		if err != nil {
			h.Log.Error("broadcast: error with select channel by id",
				"channelID", targetChannelID,
				"error", err,
			)
			return
		}
		channelInfo = channel
	}()

	wg.Wait()
	h.Log.Info("broadcast: both goroutines finished",
		"participants_group", len(participantsGroup),
		"participants_channel", len(participantsChannel),
		"err_group", errGroup,
		"err_channel", errChannel,
	)

	if len(participantsGroup) == 0 && len(participantsChannel) == 0 {
		if errGroup != nil && errChannel != nil {
			return fmt.Errorf("%w: group err: %v, channel err: %v", errNoParticipants, errGroup, errChannel)
		}
		return errNoParticipants
	}

	var chatTitle, chatAvatar, pushMessage string
	isGroup := len(participantsGroup) > 0

	if isGroup {
		chatTitle = groupInfo.Name
		if len(groupInfo.AvatarLinks) > 0 {
			chatAvatar = groupInfo.AvatarLinks[0]
		}
		pushMessage = rawPreviewText
	} else {
		chatTitle = channelInfo.Name
		if len(channelInfo.IconURLs) > 0 {
			chatAvatar = channelInfo.IconURLs[0]
		}
		if topicName != "" {
			pushMessage = fmt.Sprintf("# %s: %s", topicName, rawPreviewText)
		} else {
			pushMessage = rawPreviewText
		}
	}

	h.Log.Info("broadcast: chat info prepared",
		"is_group", isGroup,
		"chat_title", chatTitle,
		"push_message_len", len(pushMessage),
	)

	recipients := make(map[string]struct{}, len(participantsGroup)+len(participantsChannel))
	for _, m := range participantsGroup {
		recipients[m.UserID.String()] = struct{}{}
	}
	for _, id := range participantsChannel {
		recipients[id.String()] = struct{}{}
	}

	h.mu.RLock()
	var notOnlineUsers []string
	senderIDStr := message.Message.SenderID.String()

	for userID := range recipients {
		client, exists := h.Clients[userID]
		if !exists || client == nil {
			notOnlineUsers = append(notOnlineUsers, userID)
			continue
		}

		msg := message
		msg.Message.IsMy = userID == senderIDStr
		client.Push(msg)
	}
	h.mu.RUnlock()

	h.Log.Info("broadcast: online delivery done",
		"recipients_total", len(recipients),
		"not_online", len(notOnlineUsers),
	)

	if isSendPushNotify && len(notOnlineUsers) > 0 && pushMessage != "" {
		h.Log.Info("broadcast: preparing push notify",
			"not_online_count", len(notOnlineUsers),
			"push_message_len", len(pushMessage),
		)

		bodyBytes, err := json.Marshal(dto.Body{
			ChatID:       message.Message.ChatID.String(),
			ChatTitle:    chatTitle,
			IsGroup:      isGroup,
			SenderID:     senderIDStr,
			SenderName:   senderName,
			SenderAvatar: senderAvatar,
			ChatAvatar:   chatAvatar,
			Text:         pushMessage,
		})
		if err != nil {
			h.Log.Error("broadcast: error with marshling notify message", "error", err)
			return err
		}

		notifyEvent := dto.NotifyEvent{
			Event:   "send",
			UserIds: notOnlineUsers,
			Body:    bodyBytes,
		}

		h.Log.Info("broadcast: publishing notify event",
			"event", notifyEvent.Event,
			"user_ids_count", len(notifyEvent.UserIds),
		)
		if err := h.Producer.Publish(ctx, notifyEvent); err != nil {
			h.Log.Error("broadcast: error with publishing notify message", "error", err)
		} else {
			h.Log.Info("broadcast: notify event published")
		}
	} else {
		h.Log.Info("broadcast: push notify skipped",
			"is_send_push_notify", isSendPushNotify,
			"not_online_count", len(notOnlineUsers),
			"push_message_empty", pushMessage == "",
		)
	}

	h.Log.Info("broadcast: done")
	return nil
}

func (h *MessengerHub) sendInitialStatuses(ctx context.Context, userID gocql.UUID, client *Client) {
	if h.Redis == nil {
		return
	}

	presences, err := h.getSubscribedUsersPresences(ctx, userID)
	if err != nil {
		h.Log.Error("failed to get subscribed users presences", "error", err)
		return
	}

	if len(presences) == 0 {
		return
	}

	statusMessage := Message{
		Operation: "user_status",
		Message:   dto.Message{SenderID: userID},
		Status:    "online",
		Statuses:  presences,
	}

	client.Push(statusMessage)
}

func (s *ServiceMessenger) ReadMessageFromClient(ctx context.Context, client *Client) {
	defer s.MessengerHub.onDisconnect(ctx, client.ID)

	s.Log.Info("ws connected", "client.ID", client.ID)

	for {
		var raw json.RawMessage
		if err := client.Conn.ReadJSON(&raw); err != nil {
			if ctx.Err() != nil {
				return
			}
			s.Log.Error("error with reading message", "error", err)
			return
		}

		s.Log.Debug("inbound raw", "session", client.ID, "json", string(raw))

		var in inbound.InboundMessage
		if err := json.Unmarshal(raw, &in); err != nil {
			s.Log.Error("error with unmarshal inbound message", "json", string(raw), "error", err)
			continue
		}

		clientID, err := gocql.ParseUUID(client.ID)
		if err != nil {
			s.Log.Error("error with parse uuid user id: ", "error", err)
			return
		}

		channelID := inbound.ParseUUID(in.Message.ChannelID)
		chatID := inbound.ParseUUID(in.Message.ChatID)
		messageID := inbound.ParseSnowflake(in.Message.ID)
		replyToID := inbound.ParseSnowflake(in.Message.ReplyToID)
		createdAt := inbound.ParseTime(in.Message.CreatedAt)

		switch in.Operation {
		case "switch_community":
			if chatID == (gocql.UUID{}) {
				s.Log.Warn("switch_community: empty chat_id, skip")
				continue
			}
			s.MessengerHub.onSwitchChat(ctx, clientID, chatID)

		case "read":
			if chatID == (gocql.UUID{}) {
				s.Log.Warn("read: empty chat_id, skip")
				continue
			}
			s.MessengerHub.onRead(ctx, dto.ReadMessage{
				ChatID:    chatID,
				UserID:    clientID,
				MessageID: messageID,
				At:        time.Now(),
			})

		case "join_room":
			if chatID == (gocql.UUID{}) {
				s.Log.Warn("read: empty chat_id, skip")
				continue
			}

			if err := s.MessengerHub.addUserToVoice(ctx, chatID, clientID); err != nil {
				s.Log.Error("error with add user to voice room: ", "error", err)
				continue
			}

			s.MessengerHub.onSendAction(ctx, "join_room", dto.Message{
				ChannelID: channelID,
				ChatID:    chatID,
				SenderID:  clientID,
			})

		case "leave_room":
			if chatID == (gocql.UUID{}) {
				s.Log.Warn("read: empty chat_id, skip")
				continue
			}

			if err := s.MessengerHub.removeUserFromVoice(ctx, chatID, clientID); err != nil {
				s.Log.Error("error with remove user from voice room: ", "error", err)
				continue
			}

			s.MessengerHub.onSendAction(ctx, "leave_room", dto.Message{
				ChannelID: channelID,
				ChatID:    chatID,
				SenderID:  clientID,
			})

		case "mute":
			if chatID == (gocql.UUID{}) {
				s.Log.Warn("read: empty chat_id, skip")
				continue
			}

			if err := s.MessengerHub.muteUser(ctx, chatID, clientID); err != nil {
				s.Log.Error("error with muted user in voice room: ", "error", err)
				continue
			}
			s.MessengerHub.onSendAction(ctx, "mute", dto.Message{
				ChannelID: channelID,
				ChatID:    chatID,
				SenderID:  clientID,
			})

		case "unmute":
			if chatID == (gocql.UUID{}) {
				s.Log.Warn("read: empty chat_id, skip")
				continue
			}

			if err := s.MessengerHub.unmuteUser(ctx, chatID, clientID); err != nil {
				s.Log.Error("error with unmuted user in voice room: ", "error", err)
				continue
			}

			s.MessengerHub.onSendAction(ctx, "unmute", dto.Message{
				ChannelID: channelID,
				ChatID:    chatID,
				SenderID:  clientID,
			})

		case "listen_turn_on":
			if chatID == (gocql.UUID{}) {
				s.Log.Warn("read: empty chat_id, skip")
				continue
			}

			if err := s.MessengerHub.listernTurnOn(ctx, chatID, clientID); err != nil {
				s.Log.Error("error with listen turn on user in voice room: ", "error", err)
				continue
			}

			s.MessengerHub.onSendAction(ctx, "listen_turn_on", dto.Message{
				ChannelID: channelID,
				ChatID:    chatID,
				SenderID:  clientID,
			})

		case "listen_turn_off":
			if chatID == (gocql.UUID{}) {
				s.Log.Warn("read: empty chat_id, skip")
				continue
			}

			if err := s.MessengerHub.listenTurnOff(ctx, chatID, clientID); err != nil {
				s.Log.Error("error with listen turn off user in voice room: ", "error", err)
				continue
			}

			s.MessengerHub.onSendAction(ctx, "listen_turn_off", dto.Message{
				ChannelID: channelID,
				ChatID:    chatID,
				SenderID:  clientID,
			})

		case "send":
			if chatID == (gocql.UUID{}) || in.Message.Message == "" {
				s.Log.Warn("send: empty chat_id or message, skip")
				continue
			}
			s.MessengerHub.onSendMessage(ctx, dto.AddMessage{
				ChatID:    chatID,
				SenderID:  clientID,
				Message:   in.Message.Message,
				ReplyToID: replyToID,
				IsMy:      in.Message.IsMy,
				ClientID:  in.Message.ClientID,
			})

		case "update":
			if chatID == (gocql.UUID{}) || messageID == 0 {
				s.Log.Warn("update: empty chat_id or message id, skip")
				continue
			}
			s.MessengerHub.onUpdateMesage(ctx, dto.UpdateMessage{
				ID:        messageID,
				ChatID:    chatID,
				SenderID:  clientID,
				Message:   in.Message.Message,
				ReplyToID: replyToID,
				CreatedAt: createdAt,
			})

		case "delete":
			if chatID == (gocql.UUID{}) || messageID == 0 {
				s.Log.Warn("delete: empty chat_id or message id, skip")
				continue
			}
			s.MessengerHub.onDeleteMessage(ctx, dto.DeleteMessage{
				ID:       messageID,
				ChatID:   chatID,
				SenderID: clientID,
			})

		case "send_reaction":
			if chatID == (gocql.UUID{}) || messageID == 0 || in.Reaction == nil {
				s.Log.Warn("send_reaction: missing fields, skip")
				continue
			}
			var reaction dto.Reaction
			if err := json.Unmarshal(in.Reaction, &reaction); err != nil {
				s.Log.Error("send_reaction: invalid reaction", "error", err, "raw", string(in.Reaction))
				continue
			}
			s.MessengerHub.onSendReaction(ctx, dto.Reaction{
				ChatID:    chatID,
				MessageID: messageID,
				UserID:    clientID,
				Reaction:  reaction.Reaction,
				SendedAt:  time.Now(),
			})

		case "delete_reaction":
			if chatID == (gocql.UUID{}) || messageID == 0 {
				s.Log.Warn("delete_reaction: missing fields, skip")
				continue
			}
			var reaction dto.Reaction
			if err := json.Unmarshal(in.Reaction, &reaction); err != nil {
				s.Log.Error("delete_reaction: invalid reaction", "error", err, "raw", string(in.Reaction))
				continue
			}
			s.MessengerHub.onDeleteReaction(ctx, reaction.ID, chatID, clientID, messageID, reaction.Reaction)

		case "typing_start":
			if s.MessengerHub.Redis == nil || chatID == (gocql.UUID{}) {
				continue
			}
			s.MessengerHub.setUserTyping(ctx, clientID, chatID)
			go s.MessengerHub.notifySubscribers(ctx, clientID, "typing", chatID)

		case "typing_stop":
			if s.MessengerHub.Redis == nil {
				continue
			}
			s.MessengerHub.clearUserTyping(ctx, clientID)

		default:
			s.Log.Warn("unknown operation", "operation", in.Operation)
		}
	}
}

func (s *ServiceMessenger) writeMessageToClient(ctx context.Context, client *Client) {
	for {
		select {
		case <-ctx.Done():
			return
		case message, ok := <-client.Send:
			if !ok {
				return
			}

			client.Conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := client.Conn.WriteJSON(message); err != nil {
				s.Log.Error("error writing to client", "error", err)
				return
			}
		}
	}
}

// Handshake godoc
//
//	@Summary		WebSocket connection for real-time messaging
//	@Description	Establishes a WebSocket connection for real-time messaging.
//	@Description	- Requires session_id for authentication
//	@Description	- Supports operations: switch_community, read, send, update, delete
//	@Description	- Messages are broadcasted to all members of the chat
//	@Tags			messenger-websocket
//	@Accept			json
//	@Produce		json
//	@Param			session_id	path		string					true	"Session ID for authentication"	example("abc123def456")
//	@Success		101			{object}	websocket.Conn			"WebSocket connection upgraded"
//	@Failure		400			{object}	map[string]interface{}	"Invalid session ID"		example({"error":"invalid session id"})
//	@Failure		415			{object}	map[string]interface{}	"Invalid content type"		example({"error":"Content-Type must be application/json"})
//	@Failure		500			{object}	map[string]interface{}	"WebSocket upgrade failed"	example({"error":"WebSocket upgrade failed"})
//	@Router			/ws/{session_id} [get]
func (s *ServiceMessenger) Handshake(ctx *gin.Context) {
	sessionID := ctx.Param("session_id")
	if sessionID == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid session id"})
		return
	}

	response, err := s.Client.GetUserIDBySessionID(ctx.Request.Context(), &user_info.GetUserIDBySessionIDRequest{
		SessionId: sessionID,
	})
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "error with getting user id by session id"})
		return
	}

	userID, err := gocql.ParseUUID(response.GetUserId())
	if err != nil {
		s.Log.Error("error with parsing user id uuid: ", "error", err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "error with parsing user id"})
	}

	wsConn, err := upgrader.Upgrade(ctx.Writer, ctx.Request, nil)
	if err != nil {
		s.Log.Error("WebSocket upgrade failed", "error", err)
		return
	}

	subscribers, err := s.GetSubscribers(ctx.Request.Context(), userID)

	client := &Client{
		ID:   userID.String(),
		Conn: wsConn,
		Send: make(chan Message, 256),
	}

	reqCtx := ctx.Request.Context()

	s.MessengerHub.onConnect(reqCtx, client, subscribers)

	go s.writeMessageToClient(reqCtx, client)

	s.ReadMessageFromClient(reqCtx, client)
}

// LinkPreview godoc
//
//	@Summary		Get link preview
//	@Description	Fetches a preview for a given link. Supports internal PingVi links and external URLs.
//	@Description	- Internal links: returns type and message
//	@Description	- External links: fetches content type and returns preview
//	@Tags			messenger-websocket
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			Authorization	header		string					true					"Bearer JWT token"	example("Bearer eyJhbGciOiJIUzI1NiIs...")
//	@Param			link			path		string					true					"URL to preview"	example("https://example.com/image.jpg")
//	@Success		200				{object}	dto.LinkPreviewResponse	"Link preview data"		example({"type":"image","message":"https://s3.amazonaws.com/public/emoji/standart/1F600.json"})
//	@Failure		400				{object}	map[string]interface{}	"Invalid URL"			example({"error":"invalid url format"})
//	@Failure		500				{object}	map[string]interface{}	"Internal server error"	example({"error":"failed to fetch preview"})
//	@Router			/ws/preview/{link} [get]
func (s *ServiceMessenger) LinkPreview(ctx *gin.Context) {
	link := ctx.Param("link")

	u, err := url.Parse(link)
	if err != nil {
		s.Log.Error("error with parsing link: ", "error", err)
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid url format"})
		return
	}

	internalServices := []string{"groups", "channels", "s3"}

	// TODO заменить на настоящий host
	if u.Host == "pingvi.com" {
		path := strings.Split(strings.TrimPrefix(u.Path, "/"), "/")
		if len(path) >= 2 && slices.Contains(internalServices, path[0]) {
			ctx.JSON(http.StatusOK, dto.LinkPreviewResponse{
				Type:    path[1],
				Message: link,
			})
			return
		}
	}

	request, err := http.NewRequestWithContext(ctx.Request.Context(), http.MethodHead, link, nil)
	if err != nil {
		s.Log.Error("request error:", "error", err)
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	client := http.Client{
		Timeout: 5 * time.Second,
	}

	response, err := client.Do(request)
	if err != nil {
		s.Log.Error("error while requesting URL: ", "error", err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	defer response.Body.Close()

	contentType := strings.Split(response.Header.Get("Content-Type"), ";")[0]
	contentType = strings.TrimSpace(strings.ToLower(contentType))

	previewType := mimetype.GetMimeType(contentType)

	if previewType == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "A file with this extension is not supported by PingVi"})
		return
	}

	ctx.JSON(http.StatusOK, dto.LinkPreviewResponse{
		Type:    previewType,
		Message: link,
	})
}

func parseMessageCursor(ctx *gin.Context) (repository.MessageCursor, error) {
	cursor := repository.MessageCursor{
		Direction: ctx.DefaultQuery("direction", "older"),
		Limit:     defaultMessageLimit,
	}

	if cursor.Direction != "older" && cursor.Direction != "newer" {
		return cursor, errInvalidDirection
	}

	if v := ctx.Query("cursor"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return cursor, errInvalidCursor
		}
		cursor.CursorID = id
	}

	if cursor.Direction == "newer" && cursor.CursorID == 0 {
		return cursor, errMissingCursorForNewer
	}

	if v := ctx.Query("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			return cursor, errInvalidLimit
		}
		if n <= 0 {
			return cursor, errInvalidLimit
		}
		if n > maxMessageLimit {
			n = maxMessageLimit
		}
		cursor.Limit = n
	}

	return cursor, nil
}

// GetMessageFromChat отдаёт сообщения чата батчами.
//
// Query-параметры:
//
//	direction = "older" (по умолчанию) | "newer"
//	cursor    = id сообщения-якоря (необязателен для первого запроса)
//	limit     = размер батча (по умолчанию 50, максимум 200)
//
// Логика:
//   - direction=older, cursor пуст  -> последние N сообщений (новые сверху)
//   - direction=older, cursor задан -> N сообщений с id < cursor (новые сверху)
//   - direction=newer, cursor задан -> N сообщений с id > cursor (старые сверху)
func (s *ServiceMessenger) GetMessageFromChat(ctx *gin.Context) {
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

	chatID, err := gocql.ParseUUID(ctx.Param("chat_id"))
	if err != nil {
		s.Log.Error("error with parsing chat id uuid: ", "error", err)
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	cursor, err := parseMessageCursor(ctx)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	messages, err := s.Repository.SelectMessagesByChatID(ctx.Request.Context(), chatID, userID, cursor)
	if err != nil {
		s.Log.Error("error with selecting messages from chat: ", "error", err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	fmt.Println(messages)

	ctx.JSON(http.StatusOK, dto.MessagesPage{
		Messages: messages,
		HasMore:  len(messages) == cursor.Limit,
	})
}

// ClearMesagesFromChat godoc
//
//	@Summary		Clear all messages from a chat
//	@Description	Clears all messages from a specific chat. Requires appropriate permissions.
//	@Tags			messenger-websocket
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			Authorization	header		string					true					"Bearer JWT token"	example("Bearer eyJhbGciOiJIUzI1NiIs...")
//	@Param			request			body		dto.ClearMessage		true					"Chat ID"			example({"chat_id":"123e4567-e89b-12d3-a456-426614174000"})
//	@Success		200				{object}	map[string]interface{}	"Chat ID"				example({"chat_id":"123e4567-e89b-12d3-a456-426614174000"})
//	@Failure		400				{object}	map[string]interface{}	"Invalid request"		example({"error":"invalid body"})
//	@Failure		500				{object}	map[string]interface{}	"Internal server error"	example({"error":"failed to clear messages"})
//	@Router			/ws/messages/clear [delete]
func (s *ServiceMessenger) ClearMesagesFromChat(ctx *gin.Context) {
	var body dto.ClearMessage
	if err := ctx.BindJSON(&body); err != nil {
		s.Log.Error("invalid body", "error", err)
		ctx.JSON(http.StatusBadRequest, err)
		return
	}

	chatID, err := s.ClearMessagesFromCommunity(ctx.Request.Context(), body)
	if err != nil {
		s.Log.Error("error with clearing message from chat: ", "error", err)
		ctx.JSON(http.StatusInternalServerError, err)
		return
	}

	ctx.JSON(http.StatusOK, gin.H{"chat_id": chatID})
}
