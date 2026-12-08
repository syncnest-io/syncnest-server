package admin_test

import (
	"context"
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

func TestGetOverviewReturnsSystemSummary(t *testing.T) {
	controller := gomock.NewController(t)
	users := user.NewMockService(controller)
	drives := drive.NewMockService(controller)
	administrator := usermodel.User{Model: db.Model{ID: 1}, Role: usermodel.RoleAdmin, Status: usermodel.StatusEnabled}
	users.EXPECT().Current(gomock.Any(), "test-token").Return(administrator, nil)
	users.EXPECT().List(gomock.Any()).Return([]usermodel.User{
		administrator,
		{Model: db.Model{ID: 2}, Role: usermodel.RoleUser, Status: usermodel.StatusDisabled},
		{Model: db.Model{ID: 3}, Role: usermodel.RoleUser},
	}, nil)
	drives.EXPECT().GetSystemSummary(gomock.Any(), gomock.Any()).DoAndReturn(
		func(ctx context.Context, since time.Time) (drivemodel.SystemSummary, error) {
			deadline, ok := ctx.Deadline()
			if !ok || time.Until(deadline) <= 0 || time.Until(deadline) > 11*time.Second {
				t.Fatalf("overview context deadline = %v, %v", deadline, ok)
			}
			if age := time.Since(since); age < 23*time.Hour || age > 25*time.Hour {
				t.Fatalf("summary window age = %v, want about 24h", age)
			}
			return drivemodel.SystemSummary{
				FolderCount: 4, FileCount: 12, LogicalStorageBytes: 8192,
				BlobCount: 8, PhysicalStorageBytes: 6144, PendingBlobCount: 1, FailedBlobCount: 2,
				ActiveUploadCount: 3, CompletedUploadCount: 9, FailedUploadCount: 2,
				ExpiredUploadCount: 1, AbortedUploadCount: 4,
			}, nil
		},
	)

	client := newDirectoryTestClient(t, users, drives)
	ctx, call := connect.NewClientContext(context.Background())
	call.RequestHeader().Set("Authorization", "Bearer test-token")
	response, err := client.GetOverview(ctx, &adminv1.GetOverviewRequest{})
	if err != nil {
		t.Fatalf("GetOverview() error = %v", err)
	}
	if response.GetUsers().GetTotalCount() != 3 || response.GetUsers().GetEnabledCount() != 2 ||
		response.GetUsers().GetDisabledCount() != 1 || response.GetUsers().GetAdminCount() != 1 {
		t.Fatalf("GetOverview() users = %#v", response.GetUsers())
	}
	if response.GetContent().GetLogicalStorageBytes() != 8192 || response.GetContent().GetDeduplicatedBytes() != 2048 ||
		response.GetContent().GetFailedBlobCount() != 2 {
		t.Fatalf("GetOverview() content = %#v", response.GetContent())
	}
	if response.GetUploads().GetActiveCount() != 3 || response.GetUploads().GetCompleted_24HCount() != 9 ||
		response.GetUploads().GetAborted_24HCount() != 4 {
		t.Fatalf("GetOverview() uploads = %#v", response.GetUploads())
	}
	if response.GetSystem().GetStatus() != "available" || response.GetGeneratedAt() == nil {
		t.Fatalf("GetOverview() system = %#v, generated_at = %#v", response.GetSystem(), response.GetGeneratedAt())
	}
}
