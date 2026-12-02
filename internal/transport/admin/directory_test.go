package admin_test

import (
	"context"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectinprocess"
	"github.com/golang/mock/gomock"
	"github.com/samber/do/v2"

	"github.com/syncnest-io/syncnest-server/internal/module/drive"
	drivemodel "github.com/syncnest-io/syncnest-server/internal/module/drive/model"
	"github.com/syncnest-io/syncnest-server/internal/module/user"
	usermodel "github.com/syncnest-io/syncnest-server/internal/module/user/model"
	"github.com/syncnest-io/syncnest-server/internal/server"
	"github.com/syncnest-io/syncnest-server/internal/transport/admin"
	"github.com/syncnest-io/syncnest-server/pkg/db"
	syncnestv1 "github.com/syncnest-io/syncnest-server/pkg/proto/v1"
)

func TestDirectoryRPCsReturnUserAndFolderSummaries(t *testing.T) {
	controller := gomock.NewController(t)
	users := user.NewMockService(controller)
	drives := drive.NewMockService(controller)
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	administrator := usermodel.User{
		Model:       db.Model{ID: 1, CreatedAt: now.Add(-24 * time.Hour), UpdatedAt: now},
		Username:    "admin",
		DisplayName: "Administrator",
		Role:        usermodel.RoleAdmin,
	}
	listedUser := usermodel.User{
		Model:       db.Model{ID: 7, CreatedAt: now.Add(-12 * time.Hour), UpdatedAt: now},
		Username:    "linyu",
		DisplayName: "Lin Yu",
		Role:        usermodel.RoleUser,
	}
	users.EXPECT().Current(gomock.Any(), "test-token").Return(administrator, nil).AnyTimes()
	users.EXPECT().List(gomock.Any()).Return([]usermodel.User{listedUser}, nil)
	drives.EXPECT().GetOwnerSummary(gomock.Any(), int64(7)).Return(drivemodel.OwnerSummary{
		FolderCount:          1,
		FileCount:            3,
		StorageBytes:         2048,
		LastContentUpdatedAt: now,
	}, nil)
	drives.EXPECT().ListRootFolders(gomock.Any(), int64(7)).Return([]drivemodel.FolderSummary{{
		Folder: drivemodel.Entry{
			Model:    db.Model{ID: 12, UpdatedAt: now},
			OwnerID:  7,
			Name:     "Work",
			Kind:     drivemodel.EntryKindDirectory,
			Revision: 2,
		},
		FileCount:    3,
		StorageBytes: 2048,
		UpdatedAt:    now,
	}}, nil)

	client := newDirectoryTestClient(t, users, drives)
	ctx, call := connect.NewClientContext(context.Background())
	call.RequestHeader().Set("Authorization", "Bearer test-token")
	usersResponse, err := client.ListUsers(ctx, &syncnestv1.ListUsersRequest{})
	if err != nil {
		t.Fatalf("ListUsers() error = %v", err)
	}
	if len(usersResponse.GetUsers()) != 1 || usersResponse.GetUsers()[0].GetUser().GetId() != "7" || usersResponse.GetUsers()[0].GetFolderCount() != 1 {
		t.Fatalf("ListUsers() = %#v", usersResponse)
	}

	foldersResponse, err := client.ListUserFolders(ctx, &syncnestv1.ListUserFoldersRequest{UserId: "7"})
	if err != nil {
		t.Fatalf("ListUserFolders() error = %v", err)
	}
	if len(foldersResponse.GetFolders()) != 1 || foldersResponse.GetFolders()[0].GetName() != "Work" || foldersResponse.GetFolders()[0].GetStorageBytes() != 2048 {
		t.Fatalf("ListUserFolders() = %#v", foldersResponse)
	}
}

func TestDirectoryRPCsRequireAdministrator(t *testing.T) {
	controller := gomock.NewController(t)
	users := user.NewMockService(controller)
	drives := drive.NewMockService(controller)
	users.EXPECT().Current(gomock.Any(), "user-token").Return(usermodel.User{Role: usermodel.RoleUser}, nil)

	client := newDirectoryTestClient(t, users, drives)
	ctx, call := connect.NewClientContext(context.Background())
	call.RequestHeader().Set("Authorization", "Bearer user-token")
	if _, err := client.ListUsers(ctx, &syncnestv1.ListUsersRequest{}); connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Fatalf("ListUsers() error = %v, want permission denied", err)
	}
}

func newDirectoryTestClient(t *testing.T, users user.Service, drives drive.Service) syncnestv1.AdminServiceClient {
	t.Helper()
	injector := do.New()
	do.ProvideValue[user.Service](injector, users)
	do.ProvideValue[drive.Service](injector, drives)
	service, err := admin.New(injector, server.Profile{})
	if err != nil {
		t.Fatal(err)
	}
	connectServer := connect.NewServer()
	syncnestv1.RegisterAdminServiceHandler(connectServer, service)
	return syncnestv1.NewAdminServiceClient(connect.NewClient(connectinprocess.New(connectServer)))
}
