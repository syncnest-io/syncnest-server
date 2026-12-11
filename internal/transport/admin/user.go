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

func (s *Service) GetUserPolicy(ctx context.Context, request *adminv1.GetUserPolicyRequest) (*adminv1.GetUserPolicyResponse, error) {
	if err := s.requireAdmin(ctx); err != nil {
		return nil, err
	}
	userID, err := strconv.ParseInt(request.GetUserId(), 10, 64)
	if err != nil || userID <= 0 {
		return nil, connect.NewError(connect.CodeInvalidArgument, "invalid user id")
	}
	policy, err := s.users.GetPolicy(ctx, userID)
	if errors.Is(err, user.ErrInvalidUser) {
		return nil, connect.NewError(connect.CodeInvalidArgument, err.Error())
	}
	if errors.Is(err, user.ErrUserNotFound) {
		return nil, connect.NewError(connect.CodeNotFound, "user not found")
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "user policy lookup failed")
	}
	return &adminv1.GetUserPolicyResponse{Policy: userPolicyToProto(policy)}, nil
}

func (s *Service) UpdateUserPolicy(ctx context.Context, request *adminv1.UpdateUserPolicyRequest) (*adminv1.UpdateUserPolicyResponse, error) {
	if err := s.requireAdmin(ctx); err != nil {
		return nil, err
	}
	userID, err := strconv.ParseInt(request.GetUserId(), 10, 64)
	if err != nil || userID <= 0 || request.GetPolicy() == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, "invalid user policy")
	}
	policy, err := s.users.UpdatePolicy(ctx, userPolicyParams(userID, request.GetPolicy()))
	if errors.Is(err, user.ErrInvalidUser) {
		return nil, connect.NewError(connect.CodeInvalidArgument, err.Error())
	}
	if errors.Is(err, user.ErrUserNotFound) {
		return nil, connect.NewError(connect.CodeNotFound, "user not found")
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "user policy update failed")
	}
	return &adminv1.UpdateUserPolicyResponse{Policy: userPolicyToProto(policy)}, nil
}

func (s *Service) GetDefaultUserPolicy(ctx context.Context, _ *adminv1.GetDefaultUserPolicyRequest) (*adminv1.GetDefaultUserPolicyResponse, error) {
	if err := s.requireAdmin(ctx); err != nil {
		return nil, err
	}
	policy, err := s.users.GetDefaultPolicy(ctx)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "default user policy lookup failed")
	}
	return &adminv1.GetDefaultUserPolicyResponse{Policy: userPolicyToProto(policy)}, nil
}

func (s *Service) UpdateDefaultUserPolicy(ctx context.Context, request *adminv1.UpdateDefaultUserPolicyRequest) (*adminv1.UpdateDefaultUserPolicyResponse, error) {
	if err := s.requireAdmin(ctx); err != nil {
		return nil, err
	}
	if request.GetPolicy() == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, "invalid default user policy")
	}
	policy, err := s.users.UpdateDefaultPolicy(ctx, userPolicyParams(0, request.GetPolicy()))
	if errors.Is(err, user.ErrInvalidUser) {
		return nil, connect.NewError(connect.CodeInvalidArgument, err.Error())
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "default user policy update failed")
	}
	return &adminv1.UpdateDefaultUserPolicyResponse{Policy: userPolicyToProto(policy)}, nil
}

func userPolicyParams(userID int64, policy *adminv1.UserPolicy) usermodel.UserPolicyParams {
	return usermodel.UserPolicyParams{
		UserID: userID, QuotaBytes: policy.GetQuotaBytes(), MaxFileSizeBytes: policy.GetMaxFileSizeBytes(),
		MaxConcurrentUploads: policy.GetMaxConcurrentUploads(), DailyUploadBytes: policy.GetDailyUploadBytes(), DailyUploadCount: policy.GetDailyUploadCount(),
	}
}

func userPolicyToProto(policy usermodel.UserPolicy) *adminv1.UserPolicy {
	return &adminv1.UserPolicy{
		QuotaBytes: policy.QuotaBytes, MaxFileSizeBytes: policy.MaxFileSizeBytes,
		MaxConcurrentUploads: policy.MaxConcurrentUploads, DailyUploadBytes: policy.DailyUploadBytes,
		DailyUploadCount: policy.DailyUploadCount,
	}
}
