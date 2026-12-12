package service

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/golang/mock/gomock"

	"github.com/syncnest-io/syncnest-server/internal/module/drive"
	"github.com/syncnest-io/syncnest-server/internal/module/drive/model"
	"github.com/syncnest-io/syncnest-server/pkg/db"
)

func TestGetSystemSummary(t *testing.T) {
	controller := gomock.NewController(t)
	summaries := drive.NewMockSummaryDAO(controller)
	since := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	want := model.SystemSummary{FolderCount: 4, FileCount: 12, LogicalStorageBytes: 4096}
	summaries.EXPECT().GetSystemSummary(gomock.Any(), since).Return(want, nil)

	got, err := (&Service{summaries: summaries}).GetSystemSummary(context.Background(), since)
	if err != nil {
		t.Fatalf("GetSystemSummary() error = %v", err)
	}
	if got != want {
		t.Fatalf("GetSystemSummary() = %#v, want %#v", got, want)
	}
}

func TestGetSystemSummaryWrapsDAOError(t *testing.T) {
	controller := gomock.NewController(t)
	summaries := drive.NewMockSummaryDAO(controller)
	wantErr := errors.New("database unavailable")
	summaries.EXPECT().GetSystemSummary(gomock.Any(), gomock.Any()).Return(model.SystemSummary{}, wantErr)

	_, err := (&Service{summaries: summaries}).GetSystemSummary(context.Background(), time.Time{})
	if !errors.Is(err, wantErr) {
		t.Fatalf("GetSystemSummary() error = %v, want wrapped %v", err, wantErr)
	}
}

func TestGetOwnerSummaryUsesAggregate(t *testing.T) {
	controller := gomock.NewController(t)
	summaries := drive.NewMockSummaryDAO(controller)
	want := model.OwnerSummary{
		FolderCount:          2,
		FileCount:            4,
		StorageBytes:         185,
		LastContentUpdatedAt: time.Date(2026, 12, 2, 11, 0, 0, 0, time.UTC),
	}
	summaries.EXPECT().GetOwnerSummary(gomock.Any(), int64(7)).Return(want, nil)

	got, err := (&Service{summaries: summaries}).GetOwnerSummary(context.Background(), 7)
	if err != nil {
		t.Fatalf("GetOwnerSummary() error = %v", err)
	}
	if got != want {
		t.Fatalf("GetOwnerSummary() = %#v, want %#v", got, want)
	}
}

func TestGetOwnerSummaryRequiresOwner(t *testing.T) {
	_, err := (&Service{}).GetOwnerSummary(context.Background(), 0)
	if !errors.Is(err, drive.ErrInvalidFolder) {
		t.Fatalf("GetOwnerSummary() error = %v, want %v", err, drive.ErrInvalidFolder)
	}
}

func TestGetOwnerSummaryWrapsDAOError(t *testing.T) {
	controller := gomock.NewController(t)
	summaries := drive.NewMockSummaryDAO(controller)
	wantErr := errors.New("database unavailable")
	summaries.EXPECT().GetOwnerSummary(gomock.Any(), int64(7)).Return(model.OwnerSummary{}, wantErr)

	_, err := (&Service{summaries: summaries}).GetOwnerSummary(context.Background(), 7)
	if !errors.Is(err, wantErr) {
		t.Fatalf("GetOwnerSummary() error = %v, want wrapped %v", err, wantErr)
	}
}

func TestListRootFoldersUsesAggregate(t *testing.T) {
	controller := gomock.NewController(t)
	summaries := drive.NewMockSummaryDAO(controller)
	updatedAt := time.Date(2026, 12, 2, 11, 0, 0, 0, time.UTC)
	want := []model.FolderSummary{
		{
			Folder:       model.Folder{Model: db.Model{ID: 10}, OwnerID: 7, Name: "Work", Revision: 1},
			FileCount:    2,
			StorageBytes: 150,
			UpdatedAt:    updatedAt,
		},
	}
	summaries.EXPECT().ListRootFolders(gomock.Any(), int64(7)).Return(want, nil)

	got, err := (&Service{summaries: summaries}).ListRootFolders(context.Background(), 7)
	if err != nil {
		t.Fatalf("ListRootFolders() error = %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ListRootFolders() = %#v, want %#v", got, want)
	}
}

func TestListRootFoldersRequiresOwner(t *testing.T) {
	_, err := (&Service{}).ListRootFolders(context.Background(), 0)
	if !errors.Is(err, drive.ErrInvalidFolder) {
		t.Fatalf("ListRootFolders() error = %v, want %v", err, drive.ErrInvalidFolder)
	}
}

func TestListRootFoldersWrapsDAOError(t *testing.T) {
	controller := gomock.NewController(t)
	summaries := drive.NewMockSummaryDAO(controller)
	wantErr := errors.New("database unavailable")
	summaries.EXPECT().ListRootFolders(gomock.Any(), int64(7)).Return(nil, wantErr)

	_, err := (&Service{summaries: summaries}).ListRootFolders(context.Background(), 7)
	if !errors.Is(err, wantErr) {
		t.Fatalf("ListRootFolders() error = %v, want wrapped %v", err, wantErr)
	}
}
