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
	"github.com/syncnest-io/syncnest-server/pkg/db"
)

func TestUpdateUserChangesProfileAndInvalidatesSessions(t *testing.T) {
	users := user.NewMockUserDAO(gomock.NewController(t))
	stored := &model.User{
		Model:          db.Model{ID: 7},
		Username:       "linyu",
		DisplayName:    "Lin Yu",
		Role:           model.RoleUser,
		Status:         model.StatusEnabled,
		SessionVersion: 3,
	}
	users.EXPECT().FindOneByID(gomock.Any(), int64(7)).Return(stored, nil)
	users.EXPECT().UpdateOne(gomock.Any(), stored, gomock.Any()).DoAndReturn(
		func(_ context.Context, _ *model.User, update map[string]any) error {
			if update["display_name"] != "Lin" || update["role"] != model.RoleAdmin ||
				update["status"] != model.StatusDisabled || update["session_version"] != uint64(4) {
				t.Fatalf("update = %#v", update)
			}
			passwordHash, ok := update["password_hash"].([]byte)
			if !ok || bcrypt.CompareHashAndPassword(passwordHash, []byte("new-secret")) != nil {
				t.Fatalf("password hash = %#v", update["password_hash"])
			}
			return nil
		},
	)
	service, err := NewWithUserDAO(users)
	if err != nil {
		t.Fatal(err)
	}
	updated, err := service.Update(context.Background(), model.UpdateUserParams{
		ID:          7,
		DisplayName: " Lin ",
		Role:        model.RoleAdmin,
		Status:      model.StatusDisabled,
		Password:    "new-secret",
	})
	if err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	if updated.DisplayName != "Lin" || updated.Role != model.RoleAdmin ||
		updated.Status != model.StatusDisabled || updated.SessionVersion != 4 {
		t.Fatalf("Update() = %#v", updated)
	}
}

func TestUpdateUserRejectsMissingUser(t *testing.T) {
	users := user.NewMockUserDAO(gomock.NewController(t))
	users.EXPECT().FindOneByID(gomock.Any(), int64(99)).Return(nil, gorm.ErrRecordNotFound)
	service, err := NewWithUserDAO(users)
	if err != nil {
		t.Fatal(err)
	}
	_, err = service.Update(context.Background(), model.UpdateUserParams{
		ID: 99, DisplayName: "Missing", Role: model.RoleUser, Status: model.StatusEnabled,
	})
	if !errors.Is(err, user.ErrUserNotFound) {
		t.Fatalf("Update() error = %v, want ErrUserNotFound", err)
	}
}
