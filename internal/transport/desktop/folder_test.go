package desktop

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectinprocess"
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

func TestListFoldersReturnsCurrentUsersSynchronizationRoots(t *testing.T) {
	controller := gomock.NewController(t)
	drives := drive.NewMockService(controller)
	users := user.NewMockService(controller)
	modifiedAt := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	users.EXPECT().Current(gomock.Any(), "access-token").Return(usermodel.User{Model: db.Model{ID: 7}}, nil)
	drives.EXPECT().ListRootFolders(gomock.Any(), int64(7)).Return([]model.FolderSummary{{
		Folder: model.Folder{
			Model:           db.Model{ID: 30},
			Name:            "Projects",
			Revision:        2,
			ClientUpdatedAt: sql.NullTime{Time: modifiedAt, Valid: true},
		},
	}}, nil)

	client := newDirectoryClient(t, &Service{drive: drives, users: users})
	ctx, call := connect.NewClientContext(context.Background())
	call.RequestHeader().Set("Authorization", "Bearer access-token")
	response, err := client.ListFolders(ctx, &desktopv1.ListFoldersRequest{})
	if err != nil {
		t.Fatalf("ListFolders() error = %v", err)
	}
	if response.GetTotalCount() != 1 || response.GetFolders()[0].GetId() != "30" || response.GetFolders()[0].GetRevision() != 2 {
		t.Fatalf("ListFolders() = %#v", response)
	}
}

func TestRenameFolderUpdatesCurrentUsersFolder(t *testing.T) {
	controller := gomock.NewController(t)
	drives := drive.NewMockService(controller)
	users := user.NewMockService(controller)
	users.EXPECT().Current(gomock.Any(), "access-token").Return(usermodel.User{Model: db.Model{ID: 7}}, nil)
	drives.EXPECT().RenameFolder(gomock.Any(), int64(7), int64(30), "Work", uint64(2)).Return(
		model.Folder{Model: db.Model{ID: 30}, Name: "Work", Revision: 3}, nil,
	)

	client := newDirectoryClient(t, &Service{drive: drives, users: users})
	ctx, call := connect.NewClientContext(context.Background())
	call.RequestHeader().Set("Authorization", "Bearer access-token")
	response, err := client.RenameFolder(ctx, &desktopv1.RenameFolderRequest{
		FolderId: "30", Name: "Work", ExpectedRevision: 2,
	})
	if err != nil {
		t.Fatalf("RenameFolder() error = %v", err)
	}
	if response.GetFolder().GetName() != "Work" || response.GetFolder().GetRevision() != 3 {
		t.Fatalf("RenameFolder() = %#v", response)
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

func TestDeleteEntryDeletesCurrentUsersRemoteEntry(t *testing.T) {
	controller := gomock.NewController(t)
	drives := drive.NewMockService(controller)
	users := user.NewMockService(controller)
	users.EXPECT().Current(gomock.Any(), "access-token").Return(usermodel.User{Model: db.Model{ID: 7}}, nil)
	drives.EXPECT().DeleteEntry(gomock.Any(), int64(7), int64(30), int64(40), uint64(3)).Return(nil)

	client := newDesktopClient(t, &Service{drive: drives, users: users})
	ctx, call := connect.NewClientContext(context.Background())
	call.RequestHeader().Set("Authorization", "Bearer access-token")
	_, err := client.DeleteEntry(ctx, &desktopv1.DeleteEntryRequest{
		FolderId: "30", EntryId: "40", ExpectedRevision: 3,
	})
	if err != nil {
		t.Fatalf("DeleteEntry() error = %v", err)
	}
}

func TestListEntryChangesReturnsCursorPageWithPreviousPath(t *testing.T) {
	controller := gomock.NewController(t)
	drives := drive.NewMockService(controller)
	users := user.NewMockService(controller)
	changedAt := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	users.EXPECT().Current(gomock.Any(), "access-token").Return(usermodel.User{Model: db.Model{ID: 7}}, nil)
	drives.EXPECT().ListEntryChanges(gomock.Any(), int64(7), int64(30), uint64(4), uint32(100)).Return(model.EntryChangesPage{
		Changes: []model.EntryChange{{
			Model: db.Model{ID: 5}, EntryID: 40, RelativePath: "Projects/notes.txt",
			PreviousRelativePath: "notes.txt",
			Kind:                 model.EntryChangeKindMoved, EntryKind: model.EntryKindFile,
			Revision: 3, ChangedAt: changedAt,
		}},
		NextSequence: 5,
	}, nil)

	client := newDesktopClient(t, &Service{drive: drives, users: users})
	ctx, call := connect.NewClientContext(context.Background())
	call.RequestHeader().Set("Authorization", "Bearer access-token")
	response, err := client.ListEntryChanges(ctx, &desktopv1.ListEntryChangesRequest{
		FolderId: "30", AfterSequence: 4, PageSize: 100,
	})
	if err != nil {
		t.Fatalf("ListEntryChanges() error = %v", err)
	}
	if len(response.GetChanges()) != 1 || response.GetNextSequence() != 5 ||
		response.GetChanges()[0].GetEntryId() != "40" ||
		response.GetChanges()[0].GetKind() != "moved" ||
		response.GetChanges()[0].GetPreviousRelativePath() != "notes.txt" ||
		!response.GetChanges()[0].GetChangedAt().AsTime().Equal(changedAt) {
		t.Fatalf("ListEntryChanges() response = %#v", response)
	}
}

func TestDeleteFolderDeletesCurrentUsersFolder(t *testing.T) {
	controller := gomock.NewController(t)
	drives := drive.NewMockService(controller)
	users := user.NewMockService(controller)
	users.EXPECT().Current(gomock.Any(), "access-token").Return(usermodel.User{Model: db.Model{ID: 7}}, nil)
	drives.EXPECT().DeleteFolder(gomock.Any(), int64(7), int64(30), uint64(2)).Return(nil)

	client := newDesktopClient(t, &Service{drive: drives, users: users})
	ctx, call := connect.NewClientContext(context.Background())
	call.RequestHeader().Set("Authorization", "Bearer access-token")
	if _, err := client.DeleteFolder(ctx, &desktopv1.DeleteFolderRequest{FolderId: "30", ExpectedRevision: 2}); err != nil {
		t.Fatalf("DeleteFolder() error = %v", err)
	}
}

func TestDeleteFolderMapsMissingFolderToNotFound(t *testing.T) {
	controller := gomock.NewController(t)
	drives := drive.NewMockService(controller)
	users := user.NewMockService(controller)
	users.EXPECT().Current(gomock.Any(), "access-token").Return(usermodel.User{Model: db.Model{ID: 7}}, nil)
	drives.EXPECT().DeleteFolder(gomock.Any(), int64(7), int64(30), uint64(2)).Return(drive.ErrFolderNotFound)

	client := newDesktopClient(t, &Service{drive: drives, users: users})
	ctx, call := connect.NewClientContext(context.Background())
	call.RequestHeader().Set("Authorization", "Bearer access-token")
	_, err := client.DeleteFolder(ctx, &desktopv1.DeleteFolderRequest{FolderId: "30", ExpectedRevision: 2})
	if connect.CodeOf(err) != connect.CodeNotFound {
		t.Fatalf("DeleteFolder() error = %v", err)
	}
}

func newDirectoryClient(t *testing.T, service desktopv1.DirectoryServiceHandler) desktopv1.DirectoryServiceClient {
	t.Helper()
	server := connect.NewServer()
	desktopv1.RegisterDirectoryServiceHandler(server, service)
	return desktopv1.NewDirectoryServiceClient(connect.NewClient(connectinprocess.New(server)))
}
