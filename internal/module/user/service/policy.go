package service

import (
	"context"
	"fmt"

	"github.com/syncnest-io/syncnest-server/internal/module/user"
	"github.com/syncnest-io/syncnest-server/internal/module/user/model"
	"github.com/syncnest-io/syncnest-server/pkg/db"
)

func (s *Service) GetPolicy(ctx context.Context, userID int64) (model.UserPolicy, error) {
	if userID <= 0 {
		return model.UserPolicy{}, fmt.Errorf("%w: user id is required", user.ErrInvalidUser)
	}
	if s.users != nil {
		if _, err := s.users.FindOneByID(ctx, userID); db.IsRecordNotFound(err) {
			return model.UserPolicy{}, user.ErrUserNotFound
		} else if err != nil {
			return model.UserPolicy{}, fmt.Errorf("find user: %w", err)
		}
	}
	if s.policies == nil {
		policy := model.DefaultPolicy()
		policy.UserID = userID
		return policy, nil
	}
	stored, err := s.policies.FindOne(ctx, &model.UserPolicyFilter{UserID: db.Eq(userID)})
	if db.IsRecordNotFound(err) {
		defaults, defaultErr := s.GetDefaultPolicy(ctx)
		if defaultErr != nil {
			return model.UserPolicy{}, defaultErr
		}
		defaults.UserID = userID
		defaults.ID = 0
		return defaults, nil
	}
	if err != nil {
		return model.UserPolicy{}, fmt.Errorf("find user policy: %w", err)
	}
	return *stored, nil
}

func (s *Service) GetDefaultPolicy(ctx context.Context) (model.UserPolicy, error) {
	if s.policies == nil {
		return model.DefaultPolicy(), nil
	}
	stored, err := s.policies.FindOne(ctx, &model.UserPolicyFilter{UserID: db.Eq(int64(0))})
	if db.IsRecordNotFound(err) {
		return model.DefaultPolicy(), nil
	}
	if err != nil {
		return model.UserPolicy{}, fmt.Errorf("find default user policy: %w", err)
	}
	return *stored, nil
}

func (s *Service) UpdatePolicy(ctx context.Context, params model.UserPolicyParams) (model.UserPolicy, error) {
	if params.UserID <= 0 {
		return model.UserPolicy{}, fmt.Errorf("%w: user id is required", user.ErrInvalidUser)
	}
	if s.users != nil {
		if _, err := s.users.FindOneByID(ctx, params.UserID); db.IsRecordNotFound(err) {
			return model.UserPolicy{}, user.ErrUserNotFound
		} else if err != nil {
			return model.UserPolicy{}, fmt.Errorf("find user: %w", err)
		}
	}
	return s.updatePolicy(ctx, params)
}

func (s *Service) UpdateDefaultPolicy(ctx context.Context, params model.UserPolicyParams) (model.UserPolicy, error) {
	params.UserID = 0
	return s.updatePolicy(ctx, params)
}

func (s *Service) updatePolicy(ctx context.Context, params model.UserPolicyParams) (model.UserPolicy, error) {
	if params.MaxFileSizeBytes == 0 {
		params.MaxFileSizeBytes = model.DefaultPolicy().MaxFileSizeBytes
	}
	if s.policies == nil {
		return model.UserPolicy{}, fmt.Errorf("%w: policy storage is unavailable", user.ErrInvalidUser)
	}
	stored, err := s.policies.FindOne(ctx, &model.UserPolicyFilter{UserID: db.Eq(params.UserID)})
	if db.IsRecordNotFound(err) {
		created := model.UserPolicy{UserID: params.UserID, QuotaBytes: params.QuotaBytes, MaxFileSizeBytes: params.MaxFileSizeBytes, MaxConcurrentUploads: params.MaxConcurrentUploads, DailyUploadBytes: params.DailyUploadBytes, DailyUploadCount: params.DailyUploadCount}
		if err := s.policies.Create(ctx, &created); err != nil {
			return model.UserPolicy{}, fmt.Errorf("create user policy: %w", err)
		}
		return created, nil
	}
	if err != nil {
		return model.UserPolicy{}, fmt.Errorf("find user policy: %w", err)
	}
	update := map[string]any{"quota_bytes": params.QuotaBytes, "max_file_size_bytes": params.MaxFileSizeBytes, "max_concurrent_uploads": params.MaxConcurrentUploads, "daily_upload_bytes": params.DailyUploadBytes, "daily_upload_count": params.DailyUploadCount}
	if err := s.policies.UpdateOne(ctx, stored, update); err != nil {
		return model.UserPolicy{}, fmt.Errorf("update user policy: %w", err)
	}
	stored.QuotaBytes = params.QuotaBytes
	stored.MaxFileSizeBytes = params.MaxFileSizeBytes
	stored.MaxConcurrentUploads = params.MaxConcurrentUploads
	stored.DailyUploadBytes = params.DailyUploadBytes
	stored.DailyUploadCount = params.DailyUploadCount
	return *stored, nil
}
