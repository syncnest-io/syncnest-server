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
	drivev1 "github.com/syncnest-io/syncnest-server/pkg/proto/syncnest/desktop/v1/drive"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestAddFolderCreatesDesktopDriveEntry(t *testing.T) {
	controller := gomock.NewController(t)
	drives := drive.NewMockService(controller)
	users := user.NewMockService(controller)
	modifiedAt := time.Date(2026, 12, 2, 10, 0, 0, 123, time.UTC)
	users.EXPECT().Current(gomock.Any(), "access-token").Return(usermodel.User{Model: db.Model{ID: 7}}, nil)
	drives.EXPECT().AddFolder(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, params model.AddFolderParams) (model.Entry, error) {
		if params.OwnerID != 7 || params.ParentID != 12 || params.Name != "Projects" || !params.ClientUpdatedAt.Equal(modifiedAt) {
			t.Fatalf("params = %#v", params)
		}
		return model.Entry{
			Model:           db.Model{ID: 30},
			ParentID:        params.ParentID,
			Name:            params.Name,
			Kind:            model.EntryKindDirectory,
			Revision:        1,
			ClientUpdatedAt: sql.NullTime{Time: modifiedAt, Valid: true},
		}, nil
	})

	client := newDesktopClient(t, &Service{drive: drives, users: users})
	ctx, call := connect.NewClientContext(context.Background())
	call.RequestHeader().Set("Authorization", "Bearer access-token")
	response, err := client.AddFolder(ctx, &drivev1.AddFolderRequest{
		ParentId:   "12",
		Name:       "Projects",
		ModifiedAt: timestamppb.New(modifiedAt),
	})
	if err != nil {
		t.Fatalf("AddFolder() error = %v", err)
	}
	if response.GetEntry().GetId() != "30" || response.GetEntry().GetParentId() != "12" || response.GetEntry().GetName() != "Projects" {
		t.Fatalf("response = %#v", response)
	}
}

func TestAddFolderMapsExistingEntryToAlreadyExists(t *testing.T) {
	controller := gomock.NewController(t)
	drives := drive.NewMockService(controller)
	users := user.NewMockService(controller)
	users.EXPECT().Current(gomock.Any(), "access-token").Return(usermodel.User{Model: db.Model{ID: 7}}, nil)
	drives.EXPECT().AddFolder(gomock.Any(), gomock.Any()).Return(model.Entry{}, drive.ErrEntryExists)

	client := newDesktopClient(t, &Service{drive: drives, users: users})
	ctx, call := connect.NewClientContext(context.Background())
	call.RequestHeader().Set("Authorization", "Bearer access-token")
	_, err := client.AddFolder(ctx, &drivev1.AddFolderRequest{Name: "Projects"})
	if connect.CodeOf(err) != connect.CodeAlreadyExists {
		t.Fatalf("AddFolder() error = %v", err)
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
	if _, err := client.DeleteFolder(ctx, &drivev1.DeleteFolderRequest{FolderId: "30"}); err != nil {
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
	_, err := client.DeleteFolder(ctx, &drivev1.DeleteFolderRequest{FolderId: "30"})
	if connect.CodeOf(err) != connect.CodeNotFound {
		t.Fatalf("DeleteFolder() error = %v", err)
	}
}
