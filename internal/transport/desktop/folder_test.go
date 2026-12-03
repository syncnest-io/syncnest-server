package desktop

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/golang/mock/gomock"

	"github.com/syncnest-io/syncnest-server/internal/module/drive"
	"github.com/syncnest-io/syncnest-server/internal/module/drive/model"
	"github.com/syncnest-io/syncnest-server/internal/module/user"
	usermodel "github.com/syncnest-io/syncnest-server/internal/module/user/model"
	"github.com/syncnest-io/syncnest-server/pkg/db"
	desktopv1 "github.com/syncnest-io/syncnest-server/pkg/proto/syncnest/desktop/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestAddFolderCreatesSynchronizationRoot(t *testing.T) {
	controller := gomock.NewController(t)
	drives := drive.NewMockService(controller)
	users := user.NewMockService(controller)
	modifiedAt := time.Date(2026, 12, 2, 10, 0, 0, 123, time.UTC)
	users.EXPECT().Current(gomock.Any(), "access-token").Return(usermodel.User{Model: db.Model{ID: 7}}, nil)
	drives.EXPECT().AddFolder(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, params model.AddFolderParams) (model.Folder, error) {
		if params.OwnerID != 7 || params.Name != "Projects" || !params.ClientUpdatedAt.Equal(modifiedAt) {
			t.Fatalf("params = %#v", params)
		}
		return model.Folder{
			Model:           db.Model{ID: 30},
			Name:            params.Name,
			Revision:        1,
			ClientUpdatedAt: sql.NullTime{Time: modifiedAt, Valid: true},
		}, nil
	})

	client := newDesktopClient(t, &Service{drive: drives, users: users})
	ctx, call := connect.NewClientContext(context.Background())
	call.RequestHeader().Set("Authorization", "Bearer access-token")
	response, err := client.AddFolder(ctx, &desktopv1.AddFolderRequest{
		Name:       "Projects",
		ModifiedAt: timestamppb.New(modifiedAt),
	})
	if err != nil {
		t.Fatalf("AddFolder() error = %v", err)
	}
	if response.GetFolder().GetId() != "30" || response.GetFolder().GetName() != "Projects" {
		t.Fatalf("response = %#v", response)
	}
}

func TestAddFolderMapsExistingEntryToAlreadyExists(t *testing.T) {
	controller := gomock.NewController(t)
	drives := drive.NewMockService(controller)
	users := user.NewMockService(controller)
	users.EXPECT().Current(gomock.Any(), "access-token").Return(usermodel.User{Model: db.Model{ID: 7}}, nil)
	drives.EXPECT().AddFolder(gomock.Any(), gomock.Any()).Return(model.Folder{}, drive.ErrEntryExists)

	client := newDesktopClient(t, &Service{drive: drives, users: users})
	ctx, call := connect.NewClientContext(context.Background())
	call.RequestHeader().Set("Authorization", "Bearer access-token")
	_, err := client.AddFolder(ctx, &desktopv1.AddFolderRequest{Name: "Projects"})
	if connect.CodeOf(err) != connect.CodeAlreadyExists {
		t.Fatalf("AddFolder() error = %v", err)
	}
}

func TestAddDirectoryCreatesEntryBelowFolder(t *testing.T) {
	controller := gomock.NewController(t)
	drives := drive.NewMockService(controller)
	users := user.NewMockService(controller)
	users.EXPECT().Current(gomock.Any(), "access-token").Return(usermodel.User{Model: db.Model{ID: 7}}, nil)
	drives.EXPECT().AddDirectory(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, params model.AddDirectoryParams) (model.Entry, error) {
		if params.OwnerID != 7 || params.FolderID != 30 || params.ParentID != 12 || params.Name != "Design" {
			t.Fatalf("params = %#v", params)
		}
		return model.Entry{Model: db.Model{ID: 40}, FolderID: 30, ParentID: 12, Name: "Design", Kind: model.EntryKindDirectory}, nil
	})

	client := newDesktopClient(t, &Service{drive: drives, users: users})
	ctx, call := connect.NewClientContext(context.Background())
	call.RequestHeader().Set("Authorization", "Bearer access-token")
	response, err := client.AddDirectory(ctx, &desktopv1.AddDirectoryRequest{FolderId: "30", ParentId: "12", Name: "Design"})
	if err != nil {
		t.Fatalf("AddDirectory() error = %v", err)
	}
	if response.GetEntry().GetId() != "40" || response.GetEntry().GetFolderId() != "30" || response.GetEntry().GetParentId() != "12" {
		t.Fatalf("response = %#v", response)
	}
}

func TestListDirectoryReturnsRemoteEntries(t *testing.T) {
	controller := gomock.NewController(t)
	drives := drive.NewMockService(controller)
	users := user.NewMockService(controller)
	modifiedAt := time.Date(2026, 12, 3, 10, 0, 0, 123000000, time.UTC)
	users.EXPECT().Current(gomock.Any(), "access-token").Return(usermodel.User{Model: db.Model{ID: 7}}, nil)
	drives.EXPECT().ListDirectory(gomock.Any(), int64(7), int64(30), "Design").Return([]model.Entry{{
		Model:           db.Model{ID: 40},
		FolderID:        30,
		ParentID:        12,
		Name:            "plan.pdf",
		Kind:            model.EntryKindFile,
		Revision:        2,
		ClientUpdatedAt: sql.NullTime{Time: modifiedAt, Valid: true},
	}}, nil)

	client := newDesktopClient(t, &Service{drive: drives, users: users})
	ctx, call := connect.NewClientContext(context.Background())
	call.RequestHeader().Set("Authorization", "Bearer access-token")
	response, err := client.ListDirectory(ctx, &desktopv1.ListDirectoryRequest{FolderId: "30", RelativePath: "Design"})
	if err != nil {
		t.Fatalf("ListDirectory() error = %v", err)
	}
	if len(response.GetEntries()) != 1 || response.GetEntries()[0].GetName() != "plan.pdf" {
		t.Fatalf("ListDirectory() response = %#v", response)
	}
	if !response.GetEntries()[0].GetModifiedAt().AsTime().Equal(modifiedAt) {
		t.Fatalf("modified_at = %v, want %v", response.GetEntries()[0].GetModifiedAt(), modifiedAt)
	}
}

func TestDeleteFolderDeletesCurrentUsersFolder(t *testing.T) {
	controller := gomock.NewController(t)
	drives := drive.NewMockService(controller)
	users := user.NewMockService(controller)
	users.EXPECT().Current(gomock.Any(), "access-token").Return(usermodel.User{Model: db.Model{ID: 7}}, nil)
	drives.EXPECT().DeleteFolder(gomock.Any(), int64(7), int64(30)).Return(nil)

	client := newDesktopClient(t, &Service{drive: drives, users: users})
	ctx, call := connect.NewClientContext(context.Background())
	call.RequestHeader().Set("Authorization", "Bearer access-token")
	if _, err := client.DeleteFolder(ctx, &desktopv1.DeleteFolderRequest{FolderId: "30"}); err != nil {
		t.Fatalf("DeleteFolder() error = %v", err)
	}
}

func TestDeleteFolderMapsMissingFolderToNotFound(t *testing.T) {
	controller := gomock.NewController(t)
	drives := drive.NewMockService(controller)
	users := user.NewMockService(controller)
	users.EXPECT().Current(gomock.Any(), "access-token").Return(usermodel.User{Model: db.Model{ID: 7}}, nil)
	drives.EXPECT().DeleteFolder(gomock.Any(), int64(7), int64(30)).Return(drive.ErrFolderNotFound)

	client := newDesktopClient(t, &Service{drive: drives, users: users})
	ctx, call := connect.NewClientContext(context.Background())
	call.RequestHeader().Set("Authorization", "Bearer access-token")
	_, err := client.DeleteFolder(ctx, &desktopv1.DeleteFolderRequest{FolderId: "30"})
	if connect.CodeOf(err) != connect.CodeNotFound {
		t.Fatalf("DeleteFolder() error = %v", err)
	}
}
