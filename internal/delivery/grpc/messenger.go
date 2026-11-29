package deliverygrpc

import (
	"context"
	"log/slog"

	pb "github.com/Flikest/PingVi_backend/gen/go/messenger"
	servicegrpc "github.com/Flikest/PingVi_backend/internal/services/grpc"
	"github.com/gocql/gocql"
	"google.golang.org/grpc"
)

type HandlerMessenger struct {
	pb.UnimplementedMessengerServer
	Service *servicegrpc.ServiceMessenger
	Log     *slog.Logger
}

func RegisterMessengerServer(
	srv *grpc.Server,
	service *servicegrpc.ServiceMessenger,
	log *slog.Logger,
) {
	pb.RegisterMessengerServer(srv, &HandlerMessenger{
		Service: service,
		Log:     log,
	})
}

func (h *HandlerMessenger) GetChatExists(
	ctx context.Context,
	req *pb.GetChatExistsRequest,
) (*pb.GetChatExistsResponse, error) {
	userID, err := gocql.ParseUUID(req.GetUserId())
	if err != nil {
		h.Log.Error("Error parsing user ID", "error", err)
		return nil, err
	}

	peerID, err := gocql.ParseUUID(req.PeerId)
	if err != nil {
		h.Log.Error("Error parsing peer ID", "error", err)
		return nil, err
	}

	chatID, err := h.Service.ChatExists(ctx, userID, peerID)
	if err != nil {
		h.Log.Error("Error getting user chat exists", "error", err)
		return nil, err
	}

	h.Log.Info("GetChatExists request completed")
	return &pb.GetChatExistsResponse{
		ChatId: chatID,
	}, nil
}

func (h *HandlerMessenger) GetUserPermission(
	ctx context.Context,
	req *pb.GetUserPermissionRequest,
) (*pb.GetUserPermissionResponse, error) {
	userID, err := gocql.ParseUUID(req.GetUserId())
	if err != nil {
		h.Log.Error("Error parsing user ID", "error", err)
		return nil, err
	}

	channelID, err := gocql.ParseUUID(req.GetChannelId())
	if err != nil {
		h.Log.Error("Error parsing channel ID", "error", err)
		return nil, err
	}

	permission, err := h.Service.GetUserPermission(ctx, userID, channelID)
	if err != nil {
		h.Log.Error("Error getting user permission", "error", err)
		return nil, err
	}

	h.Log.Info("GetUserPermission request completed")
	return &pb.GetUserPermissionResponse{
		Permission: permission,
	}, nil
}
