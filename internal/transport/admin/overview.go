package admin

import (
	"context"
	"time"

	"connectrpc.com/connect/v2"
	usermodel "github.com/syncnest-io/syncnest-server/internal/module/user/model"
	webv1 "github.com/syncnest-io/syncnest-server/pkg/proto/syncnest/web/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const overviewRecentWindow = 24 * time.Hour
const overviewQueryTimeout = 10 * time.Second

func (s *Service) GetOverview(ctx context.Context, _ *webv1.GetOverviewRequest) (*webv1.GetOverviewResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, overviewQueryTimeout)
	defer cancel()
	if err := s.requireAdmin(ctx); err != nil {
		return nil, err
	}

	now := time.Now()
	users, err := s.users.List(ctx)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "overview user summary failed")
	}
	driveSummary, err := s.drives.GetSystemSummary(ctx, now.Add(-overviewRecentWindow))
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "overview drive summary failed")
	}

	userStats := &webv1.OverviewUserStats{TotalCount: uint64(len(users))}
	for _, stored := range users {
		if stored.Role == usermodel.RoleAdmin {
			userStats.AdminCount++
		}
		if stored.Status == usermodel.StatusDisabled {
			userStats.DisabledCount++
		} else {
			userStats.EnabledCount++
		}
	}

	deduplicatedBytes := uint64(0)
	if driveSummary.LogicalStorageBytes > driveSummary.PhysicalStorageBytes {
		deduplicatedBytes = driveSummary.LogicalStorageBytes - driveSummary.PhysicalStorageBytes
	}

	return &webv1.GetOverviewResponse{
		Users: userStats,
		Content: &webv1.OverviewContentStats{
			FolderCount:          driveSummary.FolderCount,
			FileCount:            driveSummary.FileCount,
			LogicalStorageBytes:  driveSummary.LogicalStorageBytes,
			BlobCount:            driveSummary.BlobCount,
			PhysicalStorageBytes: driveSummary.PhysicalStorageBytes,
			DeduplicatedBytes:    deduplicatedBytes,
			PendingBlobCount:     driveSummary.PendingBlobCount,
			FailedBlobCount:      driveSummary.FailedBlobCount,
			DeletingBlobCount:    driveSummary.DeletingBlobCount,
		},
		Uploads: &webv1.OverviewUploadStats{
			ActiveCount:        driveSummary.ActiveUploadCount,
			Completed_24HCount: driveSummary.CompletedUploadCount,
			Failed_24HCount:    driveSummary.FailedUploadCount,
			Expired_24HCount:   driveSummary.ExpiredUploadCount,
			Aborted_24HCount:   driveSummary.AbortedUploadCount,
		},
		System: &webv1.OverviewSystemStatus{
			ServiceName: "syncnest-admin",
			Version:     s.profile.Version,
			StartedAt:   timestamppb.New(s.profile.StartedAt),
			Status:      "available",
		},
		GeneratedAt: timestamppb.New(now),
	}, nil
}
