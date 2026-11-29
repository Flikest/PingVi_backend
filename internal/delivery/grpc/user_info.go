package deliverygrpc

import (
	"context"
	"log/slog"
	"strings"

	pb "github.com/Flikest/PingVi_backend/gen/go/user_info"
	servicegrpc "github.com/Flikest/PingVi_backend/internal/services/grpc"
	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type HandlerUserInfo struct {
	pb.UnimplementedUserInfoServer
	Service *servicegrpc.ServiceUserInfo
	Log     *slog.Logger
}

func RegisterUserInfoServer(
	srv *grpc.Server,
	service *servicegrpc.ServiceUserInfo,
	log *slog.Logger,
) {
	pb.RegisterUserInfoServer(srv, &HandlerUserInfo{
		Service: service,
		Log:     log,
	})
}

func (h *HandlerUserInfo) GetUserNameByID(
	ctx context.Context,
	req *pb.GetUserNameByIdRequest,
) (*pb.GetUserNameByIdResponse, error) {
	userID, err := uuid.Parse(req.GetUserId())
	if err != nil {
		h.Log.Error("error with parsing user id: ", "error", err)
		return nil, status.Error(codes.InvalidArgument, "invalid user id")
	}

	if userID == uuid.Nil {
		return nil, status.Error(codes.InvalidArgument, "invalid user id")
	}

	name, err := h.Service.GetUserNameByID(ctx, userID)
	if err != nil {
		h.Log.Error("error with selecting user name: ", "error", err)
		return nil, status.Error(codes.NotFound, "user not found")
	}

	return &pb.GetUserNameByIdResponse{
		Name: name,
	}, nil
}

func (h *HandlerUserInfo) GetUserIDBySessionID(
	ctx context.Context,
	req *pb.GetUserIDBySessionIDRequest,
) (*pb.GetUserIDBySessionIDResponse, error) {
	sessionID := req.GetSessionId()

	if sessionID == "" {
		h.Log.Error("error with parsing session id")
		return nil, status.Error(codes.InvalidArgument, "invalid session id")
	}

	userID, err := h.Service.GetUserIDBySessionID(ctx, sessionID)
	if err != nil {
		h.Log.Error("error with selecting user id: ", "error", err)
		return nil, status.Error(codes.NotFound, "user not found")
	}

	return &pb.GetUserIDBySessionIDResponse{
		UserId: userID.String(),
	}, nil
}

func (h *HandlerUserInfo) GetUsersByIds(
	ctx context.Context,
	req *pb.GetUserByIDRequest,
) (*pb.GetUserByIDResponse, error) {
	var ids []uuid.UUID

	for _, userID := range req.UserIds {
		id, err := uuid.Parse(userID)
		if err != nil {
			h.Log.Error("error with parsing user id: ", "error", err)
			return nil, status.Error(codes.InvalidArgument, "invalid user id")
		}

		ids = append(ids, id)
	}

	if len(ids) <= 0 {
		h.Log.Error("invalid user id")
		return nil, status.Error(codes.InvalidArgument, "invalid user id")
	}

	users, err := h.Service.GetUsersByIds(ctx, ids)
	if err != nil {
		h.Log.Error("error with selecting users by ids: ", "error", err)
		return nil, status.Error(codes.NotFound, "user not found")
	}

	response := &pb.GetUserByIDResponse{
		Users: make([]*pb.UsersInfo, 0, len(users)),
	}
	for _, u := range users {
		response.Users = append(response.Users, &pb.UsersInfo{
			Id:     u.ID.String(),
			Name:   u.Name,
			Avatar: u.Avatar,
		})
	}

	return response, nil
}

func (h *HandlerUserInfo) GetUserByID(
	ctx context.Context,
	req *pb.GetUserByIDRequest,
) (*pb.GetUserByIDResponse, error) {
	var ids []uuid.UUID

	for _, userID := range req.UserIds {
		id, err := uuid.Parse(userID)
		if err != nil {
			h.Log.Error("error with parsing user id: ", "error", err)
			return nil, status.Error(codes.InvalidArgument, "invalid user id")
		}

		ids = append(ids, id)
	}

	var info pb.GetUserByIDResponse

	user, err := h.Service.GetUsersByIds(ctx, ids)
	if err != nil {
		h.Log.Error("error with getting user info: ", "error", err)
		return nil, status.Error(codes.NotFound, "user not found")
	}

	for _, u := range user {
		info.Users = append(info.Users, &pb.UsersInfo{
			Id:     u.ID.String(),
			Name:   u.Name,
			Avatar: u.Avatar,
		})
	}

	return &info, nil
}

func (s *HandlerUserInfo) SearchUsers(ctx context.Context, req *pb.SearchUsersRequest) (*pb.SearchUsersResponse, error) {
	query := strings.TrimSpace(req.GetQuery())
	if len([]rune(query)) < 2 {
		return &pb.SearchUsersResponse{Users: []*pb.UsersInfo{}}, nil
	}

	limit := int(req.GetLimit())
	if limit <= 0 || limit > 50 {
		limit = 20
	}

	users, err := s.Service.SearchUsersByName(ctx, query, req.GetExcludeUserId(), limit)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to search users: %v", err)
	}

	respUsers := make([]*pb.UsersInfo, 0, len(users))
	for _, u := range users {
		respUsers = append(respUsers, &pb.UsersInfo{
			Id:     u.ID,
			Name:   u.Name,
			Avatar: u.Avatar,
		})
	}

	return &pb.SearchUsersResponse{Users: respUsers}, nil
}
