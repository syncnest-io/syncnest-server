package admin_test

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/golang/mock/gomock"

	"github.com/syncnest-io/syncnest-server/internal/module/drive"
	drivemodel "github.com/syncnest-io/syncnest-server/internal/module/drive/model"
	"github.com/syncnest-io/syncnest-server/internal/module/user"
	usermodel "github.com/syncnest-io/syncnest-server/internal/module/user/model"
	"github.com/syncnest-io/syncnest-server/pkg/db"
	adminv1 "github.com/syncnest-io/syncnest-server/pkg/proto/syncnest/admin/v1"
)

func TestListTransferActivitiesReturnsRecentUploads(t *testing.T) {
	controller := gomock.NewController(t)
	users := user.NewMockService(controller)
	drives := drive.NewMockService(controller)
	now := time.Date(2026, 12, 5, 8, 30, 0, 0, time.UTC)
	administrator := usermodel.User{Model: db.Model{ID: 1}, Role: usermodel.RoleAdmin}
	owner := usermodel.User{Model: db.Model{ID: 7}, Username: "linyu", DisplayName: "Lin Yu"}

	users.EXPECT().Current(gomock.Any(), "test-token").Return(administrator, nil)
	drives.EXPECT().ListUploadSessions(gomock.Any(), 200).Return([]drivemodel.UploadSession{{
		Model:        db.Model{ID: 91, CreatedAt: now.Add(-time.Minute)},
		OwnerID:      7,
		FolderID:     12,
		Name:         "archive.zip",
		MediaType:    "application/zip",
		ExpectedSize: 4096,
		ReceivedSize: 2048,
		Status:       drivemodel.UploadStatusUploading,
		ExpiresAt:    now.Add(time.Hour),
		CompletedAt:  sql.NullTime{},
	}}, nil)
	users.EXPECT().List(gomock.Any()).Return([]usermodel.User{owner}, nil)

	client := newDirectoryTestClient(t, users, drives)
	ctx, call := connect.NewClientContext(context.Background())
	call.RequestHeader().Set("Authorization", "Bearer test-token")
	response, err := client.ListTransferActivities(ctx, &adminv1.ListTransferActivitiesRequest{Limit: 500})
	if err != nil {
		t.Fatalf("ListTransferActivities() error = %v", err)
	}
	if len(response.GetActivities()) != 1 {
		t.Fatalf("ListTransferActivities() = %#v", response)
	}
	activity := response.GetActivities()[0]
	if activity.GetId() != "91" || activity.GetOwnerUsername() != "linyu" || activity.GetTransferredBytes() != 2048 || activity.GetStatus() != "uploading" {
		t.Fatalf("activity = %#v", activity)
	}
}
