package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/bcrypt"

	"github.com/syncnest-io/syncnest-server/internal/module/user"
	"github.com/syncnest-io/syncnest-server/internal/module/user/model"
	"github.com/syncnest-io/syncnest-server/pkg/db"
)

func (s *Service) Create(ctx context.Context, params model.CreateUserParams) (model.User, error) {
	if err := ctx.Err(); err != nil {
		return model.User{}, err
	}

	username := normalizeUsername(params.Username)
	displayName := strings.TrimSpace(params.DisplayName)
	if displayName == "" {
		displayName = username
	}
	if username == "" || params.Password == "" {
		return model.User{}, fmt.Errorf("%w: username and password are required", user.ErrInvalidUser)
	}
	if params.Role != model.RoleAdmin && params.Role != model.RoleUser {
		return model.User{}, fmt.Errorf("%w: unsupported role %q", user.ErrInvalidUser, params.Role)
	}
	if _, err := s.findUser(ctx, username); err == nil {
		return model.User{}, user.ErrUserExists
	} else if !errors.Is(err, user.ErrInvalidCredentials) {
		return model.User{}, err
	}

	passwordHash, err := bcrypt.GenerateFromPassword([]byte(params.Password), bcrypt.DefaultCost)
	if err != nil {
		return model.User{}, fmt.Errorf("hash password: %w", err)
	}
	created := model.User{
		Username:       username,
		PasswordHash:   passwordHash,
		DisplayName:    displayName,
		Role:           params.Role,
		Status:         model.StatusEnabled,
		SessionVersion: 1,
	}
	if err := s.users.Create(ctx, &created); err != nil {
		return model.User{}, fmt.Errorf("create user: %w", err)
	}
	if s.policies != nil {
		defaults, defaultErr := s.GetDefaultPolicy(ctx)
		if defaultErr != nil {
			return model.User{}, fmt.Errorf("load default user policy: %w", defaultErr)
		}
		defaults.ID = 0
		defaults.UserID = created.ID
		if err := s.policies.Create(ctx, &defaults); err != nil {
			return model.User{}, fmt.Errorf("create user policy: %w", err)
		}
	}
	return created, nil
}

func (s *Service) Update(ctx context.Context, params model.UpdateUserParams) (model.User, error) {
	if err := ctx.Err(); err != nil {
		return model.User{}, err
	}
	displayName := strings.TrimSpace(params.DisplayName)
	if params.ID <= 0 || displayName == "" {
		return model.User{}, fmt.Errorf("%w: user and display name are required", user.ErrInvalidUser)
	}
	if params.Role != model.RoleAdmin && params.Role != model.RoleUser {
		return model.User{}, fmt.Errorf("%w: unsupported role %q", user.ErrInvalidUser, params.Role)
	}
	if params.Status != model.StatusEnabled && params.Status != model.StatusDisabled {
		return model.User{}, fmt.Errorf("%w: unsupported status %q", user.ErrInvalidUser, params.Status)
	}

	stored, err := s.users.FindOneByID(ctx, params.ID)
	if db.IsRecordNotFound(err) {
		return model.User{}, user.ErrUserNotFound
	}
	if err != nil {
		return model.User{}, fmt.Errorf("find user: %w", err)
	}
	update := map[string]any{
		"display_name": displayName,
		"role":         params.Role,
		"status":       params.Status,
	}
	if params.Password != "" {
		passwordHash, hashErr := bcrypt.GenerateFromPassword([]byte(params.Password), bcrypt.DefaultCost)
		if hashErr != nil {
			return model.User{}, fmt.Errorf("hash password: %w", hashErr)
		}
		update["password_hash"] = passwordHash
	}
	if params.Password != "" || effectiveStatus(stored.Status) != params.Status {
		update["session_version"] = effectiveSessionVersion(stored.SessionVersion) + 1
	}
	if err := s.users.UpdateOne(ctx, stored, update); err != nil {
		return model.User{}, fmt.Errorf("update user: %w", err)
	}
	stored.DisplayName = displayName
	stored.Role = params.Role
	stored.Status = params.Status
	if passwordHash, ok := update["password_hash"].([]byte); ok {
		stored.PasswordHash = passwordHash
	}
	if sessionVersion, ok := update["session_version"].(uint64); ok {
		stored.SessionVersion = sessionVersion
	}
	return *stored, nil
}

func (s *Service) findUser(ctx context.Context, username string) (*model.User, error) {
	stored, err := s.users.FindOne(ctx, &model.UserFilter{Username: db.Eq(normalizeUsername(username))})
	if db.IsRecordNotFound(err) {
		return nil, user.ErrInvalidCredentials
	}
	if err != nil {
		return nil, fmt.Errorf("find user: %w", err)
	}
	if stored == nil {
		return nil, user.ErrInvalidCredentials
	}
	return stored, nil
}

func normalizeUsername(username string) string {
	return strings.ToLower(strings.TrimSpace(username))
}

func effectiveStatus(status model.Status) model.Status {
	if status == "" {
		return model.StatusEnabled
	}
	return status
}

func effectiveSessionVersion(version uint64) uint64 {
	if version == 0 {
		return 1
	}
	return version
}
