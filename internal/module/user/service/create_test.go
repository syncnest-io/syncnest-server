package service

import (
	"context"
	"errors"
	"testing"

	"github.com/golang/mock/gomock"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"github.com/syncnest-io/syncnest-server/internal/module/user"
	"github.com/syncnest-io/syncnest-server/internal/module/user/model"
)

func TestServiceCreatesNormalizedUser(t *testing.T) {
	users := user.NewMockUserDAO(gomock.NewController(t))
	users.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(nil, gorm.ErrRecordNotFound)
	users.EXPECT().Create(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, created *model.User, _ ...any) error {
			if created.Username != "admin" || created.DisplayName != "Administrator" || created.Role != model.RoleAdmin ||
				created.Status != model.StatusEnabled || created.SessionVersion != 1 {
				t.Fatalf("created user = %#v", created)
			}
			if err := bcrypt.CompareHashAndPassword(created.PasswordHash, []byte("secret")); err != nil {
				t.Fatalf("password hash does not match: %v", err)
			}
			created.ID = 42
			return nil
		},
	)
	service := &Service{users: users}

	created, err := service.Create(context.Background(), model.CreateUserParams{
		Username:    " Admin ",
		Password:    "secret",
		DisplayName: " Administrator ",
		Role:        model.RoleAdmin,
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if created.ID != 42 || created.Username != "admin" {
		t.Fatalf("Create() = %#v", created)
	}
}

func TestServiceRejectsInvalidUser(t *testing.T) {
	service := &Service{users: user.NewMockUserDAO(gomock.NewController(t))}

	for _, params := range []model.CreateUserParams{
		{Password: "secret", Role: model.RoleUser},
		{Username: "admin", Role: model.RoleUser},
		{Username: "admin", Password: "secret", Role: "owner"},
	} {
		if _, err := service.Create(context.Background(), params); !errors.Is(err, user.ErrInvalidUser) {
			t.Fatalf("Create(%#v) error = %v, want ErrInvalidUser", params, err)
		}
	}
}
