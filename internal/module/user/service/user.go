package service

import (
	"context"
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

	passwordHash, err := bcrypt.GenerateFromPassword([]byte(params.Password), bcrypt.DefaultCost)
	if err != nil {
		return model.User{}, fmt.Errorf("hash password: %w", err)
	}
	created := model.User{
		Username:     username,
		PasswordHash: passwordHash,
		DisplayName:  displayName,
		Role:         params.Role,
	}
	if err := s.users.Create(ctx, &created); err != nil {
		return model.User{}, fmt.Errorf("create user: %w", err)
	}
	return created, nil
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
