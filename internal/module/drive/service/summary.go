package service

import (
	"context"
	"fmt"
	"time"

	"github.com/syncnest-io/syncnest-server/internal/module/drive"
	"github.com/syncnest-io/syncnest-server/internal/module/drive/model"
	"github.com/syncnest-io/syncnest-server/pkg/db"
)

// GetOwnerSummary returns aggregated storage usage for one owner. The
// aggregation runs in the database so callers never load every entry of the
// owner into memory.
func (s *Service) GetOwnerSummary(ctx context.Context, ownerID int64) (model.OwnerSummary, error) {
	if ownerID <= 0 {
		return model.OwnerSummary{}, fmt.Errorf("%w: owner is required", drive.ErrInvalidFolder)
	}
	summary, err := s.summaries.GetOwnerSummary(ctx, ownerID)
	if err != nil {
		return model.OwnerSummary{}, fmt.Errorf("get owner summary: %w", err)
	}
	return summary, nil
}

// ListRootFolders returns every synchronization root of one owner together
// with the aggregated file count, storage usage, and latest content time of
// its descendants.
func (s *Service) ListRootFolders(ctx context.Context, ownerID int64) ([]model.FolderSummary, error) {
	if ownerID <= 0 {
		return nil, fmt.Errorf("%w: owner is required", drive.ErrInvalidFolder)
	}
	folders, err := s.summaries.ListRootFolders(ctx, ownerID)
	if err != nil {
		return nil, fmt.Errorf("list owner folders: %w", err)
	}
	return folders, nil
}

func (s *Service) ListUploadSessions(ctx context.Context, limit int) ([]model.UploadSession, error) {
	if limit <= 0 {
		limit = 100
	} else if limit > 200 {
		limit = 200
	}
	stored, err := s.uploadSessions.Find(
		ctx,
		nil,
		db.WithOrder("-created_at,-id", []string{"created_at", "id"}),
		db.WithPaging(1, int64(limit)),
	)
	if err != nil {
		return nil, fmt.Errorf("list upload sessions: %w", err)
	}
	sessions := make([]model.UploadSession, 0, len(stored))
	for _, session := range stored {
		if session != nil {
			sessions = append(sessions, *session)
		}
	}
	return sessions, nil
}

func (s *Service) GetSystemSummary(ctx context.Context, since time.Time) (model.SystemSummary, error) {
	summary, err := s.summaries.GetSystemSummary(ctx, since)
	if err != nil {
		return model.SystemSummary{}, fmt.Errorf("get drive system summary: %w", err)
	}
	return summary, nil
}
