package admin

import (
	"context"
	"errors"
	"strconv"

	"connectrpc.com/connect/v2"
	"github.com/syncnest-io/syncnest-server/internal/module/user"
	usermodel "github.com/syncnest-io/syncnest-server/internal/module/user/model"
	adminv1 "github.com/syncnest-io/syncnest-server/pkg/proto/syncnest/admin/v1"
)

func (s *Service) CreateUser(ctx context.Context, request *adminv1.CreateUserRequest) (*adminv1.CreateUserResponse, error) {
	if err := s.requireAdmin(ctx); err != nil {
		return nil, err
	}
	created, err := s.users.Create(ctx, usermodel.CreateUserParams{
		Username:    request.GetUsername(),
		Password:    request.GetPassword(),
		DisplayName: request.GetDisplayName(),
		Role:        usermodel.Role(request.GetRole()),
	})
	if errors.Is(err, user.ErrInvalidUser) {
		return nil, connect.NewError(connect.CodeInvalidArgument, err.Error())
	}
	if errors.Is(err, user.ErrUserExists) {
		return nil, connect.NewError(connect.CodeAlreadyExists, "username already exists")
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "user creation failed")
	}
	return &adminv1.CreateUserResponse{User: userToProto(created)}, nil
}

func (s *Service) UpdateUser(ctx context.Context, request *adminv1.UpdateUserRequest) (*adminv1.UpdateUserResponse, error) {
	administrator, err := s.currentAdmin(ctx)
	if err != nil {
		return nil, err
	}
	userID, parseErr := strconv.ParseInt(request.GetUserId(), 10, 64)
	if parseErr != nil || userID <= 0 {
		return nil, connect.NewError(connect.CodeInvalidArgument, "invalid user id")
	}
	role := usermodel.Role(request.GetRole())
	status := usermodel.Status(request.GetStatus())
	if userID == administrator.ID && (role != usermodel.RoleAdmin || status != usermodel.StatusEnabled) {
		return nil, connect.NewError(connect.CodeFailedPrecondition, "administrators cannot disable or demote themselves")
	}

	updated, updateErr := s.users.Update(ctx, usermodel.UpdateUserParams{
		ID:          userID,
		Password:    request.GetPassword(),
		DisplayName: request.GetDisplayName(),
		Role:        role,
		Status:      status,
	})
	if errors.Is(updateErr, user.ErrInvalidUser) {
		return nil, connect.NewError(connect.CodeInvalidArgument, updateErr.Error())
	}
	if errors.Is(updateErr, user.ErrUserNotFound) {
		return nil, connect.NewError(connect.CodeNotFound, "user not found")
	}
	if updateErr != nil {
		return nil, connect.NewError(connect.CodeInternal, "user update failed")
	}
	return &adminv1.UpdateUserResponse{User: userToProto(updated)}, nil
}
