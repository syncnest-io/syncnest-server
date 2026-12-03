package desktop

import (
	"context"
	"database/sql"
	"io"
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

func TestUploadFileStreamsDesktopMetadataAndContent(t *testing.T) {
	controller := gomock.NewController(t)
	drives := drive.NewMockService(controller)
	users := user.NewMockService(controller)
	modifiedAt := time.Date(2026, 12, 2, 10, 0, 0, 123, time.UTC)
	users.EXPECT().Current(gomock.Any(), "access-token").Return(usermodel.User{Model: db.Model{ID: 7}}, nil)
	drives.EXPECT().UploadFile(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, params model.UploadFileParams) (model.Entry, error) {
		content, err := io.ReadAll(params.Content)
		if err != nil {
			return model.Entry{}, err
		}
		if params.OwnerID != 7 || params.FolderID != 30 || params.ParentID != 12 || params.Name != "notes.txt" || params.ExpectedSize != 5 || params.ExpectedEntryID != 44 || params.ExpectedRevision != 3 || params.ExpectedContentHash == "" || string(content) != "notes" {
			t.Fatalf("params = %#v, content = %q", params, content)
		}
		return model.Entry{
			Model:           db.Model{ID: 30},
			FolderID:        params.FolderID,
			ParentID:        params.ParentID,
			Name:            params.Name,
			Size:            params.ExpectedSize,
			MediaType:       params.MediaType,
			Kind:            model.EntryKindFile,
			Revision:        1,
			ContentHash:     params.ExpectedChecksum,
			ClientUpdatedAt: sql.NullTime{Time: modifiedAt, Valid: true},
		}, nil
	})

	client := newDesktopClient(t, &Service{drive: drives, users: users})
	ctx, call := connect.NewClientContext(context.Background())
	call.RequestHeader().Set("Authorization", "Bearer access-token")
	stream, err := client.UploadFile(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := stream.Send(&desktopv1.UploadFileRequest{Payload: &desktopv1.UploadFileRequest_Metadata{Metadata: &desktopv1.UploadFileMetadata{
		FolderId:            "30",
		ParentId:            "12",
		Name:                "notes.txt",
		Size:                5,
		ContentHash:         "0000000000000000000000000000000000000000000000000000000000000000",
		MediaType:           "text/plain",
		ModifiedAt:          timestamppb.New(modifiedAt),
		ExpectedEntryId:     "44",
		ExpectedRevision:    3,
		ExpectedContentHash: "1111111111111111111111111111111111111111111111111111111111111111",
	}}}); err != nil {
		t.Fatal(err)
	}
	for _, chunk := range []string{"no", "tes"} {
		if err := stream.Send(&desktopv1.UploadFileRequest{Payload: &desktopv1.UploadFileRequest_Chunk{Chunk: []byte(chunk)}}); err != nil {
			t.Fatal(err)
		}
	}
	response, err := stream.CloseAndReceive()
	if err != nil {
		t.Fatalf("CloseAndReceive() error = %v", err)
	}
	if response.GetEntry().GetId() != "30" || response.GetEntry().GetFolderId() != "30" || response.GetEntry().GetParentId() != "12" || response.GetEntry().GetName() != "notes.txt" || response.GetEntry().GetContentHash() == "" || response.GetEntry().GetKind() != "file" {
		t.Fatalf("response = %#v", response)
	}
}

func TestUploadFileRequiresAuthentication(t *testing.T) {
	controller := gomock.NewController(t)
	drives := drive.NewMockService(controller)
	users := user.NewMockService(controller)
	users.EXPECT().Current(gomock.Any(), "").Return(usermodel.User{}, user.ErrInvalidSession)
	client := newDesktopClient(t, &Service{drive: drives, users: users})
	stream, err := client.UploadFile(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	_, err = stream.CloseAndReceive()
	if connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Fatalf("CloseAndReceive() error = %v", err)
	}
}

func newDesktopClient(t *testing.T, service desktopv1.DesktopServiceHandler) desktopv1.DesktopServiceClient {
	t.Helper()
	server := connect.NewServer()
	desktopv1.RegisterDesktopServiceHandler(server, service)
	return desktopv1.NewDesktopServiceClient(connect.NewClient(connectinprocess.New(server)))
}
