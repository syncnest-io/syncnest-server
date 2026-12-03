package service

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/syncnest-io/syncnest-server/internal/module/drive"
	"github.com/syncnest-io/syncnest-server/internal/module/drive/model"
	"github.com/syncnest-io/syncnest-server/pkg/db"
)

func (s *Service) GetOwnerSummary(ctx context.Context, ownerID int64) (model.OwnerSummary, error) {
	folders, err := s.findOwnerFolders(ctx, ownerID)
	if err != nil {
		return model.OwnerSummary{}, err
	}
	entries, err := s.findOwnerEntries(ctx, ownerID)
	if err != nil {
		return model.OwnerSummary{}, err
	}

	summary := model.OwnerSummary{FolderCount: uint64(len(folders))}
	for _, folder := range folders {
		summary.LastContentUpdatedAt = latestFolderTime(summary.LastContentUpdatedAt, folder)
	}
	for _, entry := range entries {
		if entry.Kind == model.EntryKindFile {
			summary.FileCount++
			summary.StorageBytes += entry.Size
		}
		summary.LastContentUpdatedAt = latestEntryTime(summary.LastContentUpdatedAt, entry)
	}
	return summary, nil
}

func (s *Service) ListRootFolders(ctx context.Context, ownerID int64) ([]model.FolderSummary, error) {
	folders, err := s.findOwnerFolders(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	entries, err := s.findOwnerEntries(ctx, ownerID)
	if err != nil {
		return nil, err
	}

	summaries := make(map[int64]*model.FolderSummary, len(folders))
	for _, folder := range folders {
		summaries[folder.ID] = &model.FolderSummary{
			Folder:    *folder,
			UpdatedAt: latestFolderTime(time.Time{}, folder),
		}
	}

	for _, entry := range entries {
		summary := summaries[entry.FolderID]
		if summary == nil {
			continue
		}
		if entry.Kind == model.EntryKindFile {
			summary.FileCount++
			summary.StorageBytes += entry.Size
		}
		summary.UpdatedAt = latestEntryTime(summary.UpdatedAt, entry)
	}

	result := make([]model.FolderSummary, 0, len(summaries))
	for _, summary := range summaries {
		result = append(result, *summary)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].UpdatedAt.Equal(result[j].UpdatedAt) {
			return result[i].Folder.Name < result[j].Folder.Name
		}
		return result[i].UpdatedAt.After(result[j].UpdatedAt)
	})
	return result, nil
}

func (s *Service) findOwnerFolders(ctx context.Context, ownerID int64) ([]*model.Folder, error) {
	if ownerID <= 0 {
		return nil, fmt.Errorf("%w: owner is required", drive.ErrInvalidFolder)
	}
	folders, err := s.folders.Find(ctx, &model.FolderFilter{OwnerID: db.Eq(ownerID)})
	if err != nil {
		return nil, fmt.Errorf("list owner folders: %w", err)
	}
	return folders, nil
}

func (s *Service) findOwnerEntries(ctx context.Context, ownerID int64) ([]*model.Entry, error) {
	if ownerID <= 0 {
		return nil, fmt.Errorf("%w: owner is required", drive.ErrInvalidFolder)
	}
	entries, err := s.entries.Find(ctx, &model.EntryFilter{OwnerID: db.Eq(ownerID)})
	if err != nil {
		return nil, fmt.Errorf("list owner entries: %w", err)
	}
	return entries, nil
}

func latestEntryTime(current time.Time, entry *model.Entry) time.Time {
	candidate := entry.UpdatedAt
	if entry.ClientUpdatedAt.Valid && entry.ClientUpdatedAt.Time.After(candidate) {
		candidate = entry.ClientUpdatedAt.Time
	}
	if candidate.After(current) {
		return candidate
	}
	return current
}

func latestFolderTime(current time.Time, folder *model.Folder) time.Time {
	candidate := folder.UpdatedAt
	if folder.ClientUpdatedAt.Valid && folder.ClientUpdatedAt.Time.After(candidate) {
		candidate = folder.ClientUpdatedAt.Time
	}
	if candidate.After(current) {
		return candidate
	}
	return current
}
