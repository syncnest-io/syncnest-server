package admin_test

import (
	"context"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/golang/mock/gomock"

	"github.com/syncnest-io/syncnest-server/internal/module/drive"
	"github.com/syncnest-io/syncnest-server/internal/module/user"
	usermodel "github.com/syncnest-io/syncnest-server/internal/module/user/model"
	"github.com/syncnest-io/syncnest-server/pkg/db"
	adminv1 "github.com/syncnest-io/syncnest-server/pkg/proto/syncnest/admin/v1"
)

func TestUserManagementRPCs(t *testing.T) {
	controller := gomock.NewController(t)
	users := user.NewMockService(controller)
	drives := drive.NewMockService(controller)
	administrator := usermodel.User{
		Model: db.Model{ID: 1}, Username: "admin", Role: usermodel.RoleAdmin, Status: usermodel.StatusEnabled,
	}
	users.EXPECT().Current(gomock.Any(), "test-token").Return(administrator, nil).Times(2)
	users.EXPECT().Create(gomock.Any(), usermodel.CreateUserParams{
		Username: "linyu", Password: "secret", DisplayName: "Lin Yu", Role: usermodel.RoleUser,
	}).Return(usermodel.User{
		Model: db.Model{ID: 7}, Username: "linyu", DisplayName: "Lin Yu",
		Role: usermodel.RoleUser, Status: usermodel.StatusEnabled,
	}, nil)
	users.EXPECT().Update(gomock.Any(), usermodel.UpdateUserParams{
		ID: 7, DisplayName: "Lin", Role: usermodel.RoleAdmin, Status: usermodel.StatusDisabled,
	}).Return(usermodel.User{
		Model: db.Model{ID: 7}, Username: "linyu", DisplayName: "Lin",
		Role: usermodel.RoleAdmin, Status: usermodel.StatusDisabled,
	}, nil)

	client := newDirectoryTestClient(t, users, drives)
	ctx, call := connect.NewClientContext(context.Background())
	call.RequestHeader().Set("Authorization", "Bearer test-token")
	created, err := client.CreateUser(ctx, &adminv1.CreateUserRequest{
		Username: "linyu", Password: "secret", DisplayName: "Lin Yu", Role: "user",
	})
	if err != nil || created.GetUser().GetStatus() != "enabled" {
		t.Fatalf("CreateUser() = %#v, %v", created, err)
	}
	updated, err := client.UpdateUser(ctx, &adminv1.UpdateUserRequest{
		UserId: "7", DisplayName: "Lin", Role: "admin", Status: "disabled",
	})
	if err != nil || updated.GetUser().GetRole() != "admin" || updated.GetUser().GetStatus() != "disabled" {
		t.Fatalf("UpdateUser() = %#v, %v", updated, err)
	}
}

func TestAdministratorCannotDisableSelf(t *testing.T) {
	controller := gomock.NewController(t)
	users := user.NewMockService(controller)
	drives := drive.NewMockService(controller)
	users.EXPECT().Current(gomock.Any(), "test-token").Return(usermodel.User{
		Model: db.Model{ID: 1}, Role: usermodel.RoleAdmin, Status: usermodel.StatusEnabled,
	}, nil)

	client := newDirectoryTestClient(t, users, drives)
	ctx, call := connect.NewClientContext(context.Background())
	call.RequestHeader().Set("Authorization", "Bearer test-token")
	_, err := client.UpdateUser(ctx, &adminv1.UpdateUserRequest{
		UserId: "1", DisplayName: "Admin", Role: "admin", Status: "disabled",
	})
	if connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Fatalf("UpdateUser() error = %v, want failed precondition", err)
	}
}
