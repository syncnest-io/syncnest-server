package desktop

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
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

func TestPrepareUploadReturnsHTTPDataURL(t *testing.T) {
	controller := gomock.NewController(t)
	drives := drive.NewMockService(controller)
	users := user.NewMockService(controller)
	modifiedAt := time.Date(2026, 12, 2, 10, 0, 0, 123, time.UTC)
	expiresAt := modifiedAt.Add(time.Hour)
	users.EXPECT().Current(gomock.Any(), "access-token").Return(usermodel.User{Model: db.Model{ID: 7}}, nil)
	drives.EXPECT().PrepareUpload(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, params model.PrepareUploadParams) (model.UploadSession, error) {
		if params.OwnerID != 7 || params.FolderID != 30 || params.ParentID != 12 || params.Name != "notes.txt" || params.ExpectedEntryID != 44 || params.ExpectedRevision != 3 {
			t.Fatalf("params = %#v", params)
		}
		return model.UploadSession{Model: db.Model{ID: 99}, ExpiresAt: expiresAt}, nil
	})

	client := newDesktopClient(t, &Service{drive: drives, users: users})
	ctx, call := connect.NewClientContext(context.Background())
	call.RequestHeader().Set("Authorization", "Bearer access-token")
	response, err := client.PrepareUpload(ctx, &desktopv1.PrepareUploadRequest{
		FolderId: "30", ParentId: "12", Name: "notes.txt", Size: 5,
		ContentHash: "0000000000000000000000000000000000000000000000000000000000000000",
		MediaType:   "text/plain", ModifiedAt: timestamppb.New(modifiedAt),
		ExpectedEntryId: "44", ExpectedRevision: 3,
		ExpectedContentHash: "1111111111111111111111111111111111111111111111111111111111111111",
	})
	if err != nil {
		t.Fatalf("PrepareUpload() error = %v", err)
	}
	if response.GetUploadId() != "99" || response.GetUploadUrl() != "/files/uploads/99" || !response.GetExpiresAt().AsTime().Equal(expiresAt) {
		t.Fatalf("response = %#v", response)
	}
}

func TestCompleteUploadReturnsEntry(t *testing.T) {
	controller := gomock.NewController(t)
	drives := drive.NewMockService(controller)
	users := user.NewMockService(controller)
	users.EXPECT().Current(gomock.Any(), "access-token").Return(usermodel.User{Model: db.Model{ID: 7}}, nil)
	drives.EXPECT().CompleteUpload(gomock.Any(), int64(7), int64(99)).Return(model.Entry{
		Model: db.Model{ID: 22}, FolderID: 30, Name: "notes.txt", Kind: model.EntryKindFile,
		Size: 5, Revision: 1, ContentHash: "hash",
	}, nil)

	client := newDesktopClient(t, &Service{drive: drives, users: users})
	ctx, call := connect.NewClientContext(context.Background())
	call.RequestHeader().Set("Authorization", "Bearer access-token")
	response, err := client.CompleteUpload(ctx, &desktopv1.CompleteUploadRequest{UploadId: "99"})
	if err != nil {
		t.Fatalf("CompleteUpload() error = %v", err)
	}
	if response.GetEntry().GetId() != "22" || response.GetEntry().GetKind() != "file" {
		t.Fatalf("response = %#v", response)
	}
}

func TestPutBlobVariantMapsAuthenticatedRequest(t *testing.T) {
	controller := gomock.NewController(t)
	drives := drive.NewMockService(controller)
	users := user.NewMockService(controller)
	content := []byte("thumbnail")
	users.EXPECT().Current(gomock.Any(), "access-token").Return(usermodel.User{Model: db.Model{ID: 7}}, nil)
	drives.EXPECT().PutBlobVariant(gomock.Any(), int64(7), gomock.Any()).DoAndReturn(
		func(_ context.Context, _ int64, params model.PutBlobVariantParams) (model.BlobVariant, error) {
			if params.EntryID != 22 || params.EntryRevision != 3 || params.Variant != "grid-v1" ||
				!bytes.Equal(params.Content, content) || params.ContentHash != "checksum" ||
				params.MediaType != "image/png" || params.Width != 176 || params.Height != 128 {
				t.Fatalf("params = %#v", params)
			}
			return model.BlobVariant{
				Variant: params.Variant, MediaType: params.MediaType, Width: params.Width, Height: params.Height,
			}, nil
		},
	)

	client := newDesktopClient(t, &Service{drive: drives, users: users})
	ctx, call := connect.NewClientContext(context.Background())
	call.RequestHeader().Set("Authorization", "Bearer access-token")
	response, err := client.PutBlobVariant(ctx, &desktopv1.PutBlobVariantRequest{
		EntryId: "22", EntryRevision: 3, Variant: "grid-v1", Content: content,
		ContentHash: "checksum", MediaType: "image/png", Width: 176, Height: 128,
	})
	if err != nil {
		t.Fatalf("PutBlobVariant() error = %v", err)
	}
	if response.GetVariant() != "grid-v1" || response.GetMediaType() != "image/png" || response.GetWidth() != 176 || response.GetHeight() != 128 {
		t.Fatalf("response = %#v", response)
	}
}

func TestGetBlobVariantMapsAuthenticatedRequest(t *testing.T) {
	controller := gomock.NewController(t)
	drives := drive.NewMockService(controller)
	users := user.NewMockService(controller)
	content := []byte("thumbnail")
	users.EXPECT().Current(gomock.Any(), "access-token").Return(usermodel.User{Model: db.Model{ID: 7}}, nil)
	drives.EXPECT().GetBlobVariant(gomock.Any(), int64(7), int64(30), "media/clip.mp4", "grid-v1").Return(
		model.BlobVariantContent{
			Variant: "grid-v1", Content: content, MediaType: "image/jpeg", Width: 176, Height: 99,
		}, nil,
	)

	client := newDesktopClient(t, &Service{drive: drives, users: users})
	ctx, call := connect.NewClientContext(context.Background())
	call.RequestHeader().Set("Authorization", "Bearer access-token")
	response, err := client.GetBlobVariant(ctx, &desktopv1.GetBlobVariantRequest{
		FolderId: "30", RelativePath: "media/clip.mp4", Variant: "grid-v1",
	})
	if err != nil {
		t.Fatalf("GetBlobVariant() error = %v", err)
	}
	if !bytes.Equal(response.GetContent(), content) || response.GetVariant() != "grid-v1" ||
		response.GetMediaType() != "image/jpeg" || response.GetWidth() != 176 || response.GetHeight() != 99 {
		t.Fatalf("response = %#v", response)
	}
}

func TestHTTPUploadStreamsRawRequestBody(t *testing.T) {
	controller := gomock.NewController(t)
	drives := drive.NewMockService(controller)
	users := user.NewMockService(controller)
	users.EXPECT().Current(gomock.Any(), "access-token").Return(usermodel.User{Model: db.Model{ID: 7}}, nil)
	drives.EXPECT().UploadContent(gomock.Any(), int64(7), int64(99), uint64(0), uint64(0), uint64(0), int64(5), gomock.Any()).DoAndReturn(
		func(_ context.Context, _ int64, _ int64, offset, end, total uint64, contentLength int64, content io.Reader) error {
			if offset != 0 {
				t.Fatalf("offset = %d", offset)
			}
			if end != 0 || total != 0 || contentLength != 5 {
				t.Fatalf("range metadata = %d-%d/%d length %d", offset, end, total, contentLength)
			}
			data, err := io.ReadAll(content)
			if err != nil || string(data) != "notes" {
				t.Fatalf("content = %q, error = %v", data, err)
			}
			return nil
		},
	)
	service := &Service{drive: drives, users: users}
	request := httptest.NewRequest(http.MethodPut, "/files/uploads/99", bytes.NewBufferString("notes"))
	request.Header.Set("Authorization", "Bearer access-token")
	response := httptest.NewRecorder()
	service.fileHandler().ServeHTTP(response, request)
	if response.Code != http.StatusNoContent {
		t.Fatalf("status = %d, body = %q", response.Code, response.Body.String())
	}
}

func TestHTTPUploadResumesAtContentRangeOffset(t *testing.T) {
	controller := gomock.NewController(t)
	drives := drive.NewMockService(controller)
	users := user.NewMockService(controller)
	users.EXPECT().Current(gomock.Any(), "access-token").Return(usermodel.User{Model: db.Model{ID: 7}}, nil)
	drives.EXPECT().UploadContent(gomock.Any(), int64(7), int64(99), uint64(3), uint64(4), uint64(5), int64(2), gomock.Any()).DoAndReturn(
		func(_ context.Context, _ int64, _ int64, offset, end, total uint64, contentLength int64, content io.Reader) error {
			if offset != 3 {
				t.Fatalf("offset = %d", offset)
			}
			if end != 4 || total != 5 || contentLength != 2 {
				t.Fatalf("range metadata = %d-%d/%d length %d", offset, end, total, contentLength)
			}
			data, err := io.ReadAll(content)
			if err != nil || string(data) != "es" {
				t.Fatalf("content = %q, error = %v", data, err)
			}
			return nil
		},
	)
	service := &Service{drive: drives, users: users}
	request := httptest.NewRequest(http.MethodPut, "/files/uploads/99", bytes.NewBufferString("es"))
	request.Header.Set("Authorization", "Bearer access-token")
	request.Header.Set("Content-Range", "bytes 3-4/5")
	response := httptest.NewRecorder()
	service.fileHandler().ServeHTTP(response, request)
	if response.Code != http.StatusNoContent {
		t.Fatalf("status = %d, body = %q", response.Code, response.Body.String())
	}
}

func TestHTTPUploadRejectsInvalidContentRange(t *testing.T) {
	controller := gomock.NewController(t)
	drives := drive.NewMockService(controller)
	users := user.NewMockService(controller)
	users.EXPECT().Current(gomock.Any(), "access-token").Return(usermodel.User{Model: db.Model{ID: 7}}, nil)
	service := &Service{drive: drives, users: users}
	request := httptest.NewRequest(http.MethodPut, "/files/uploads/99", bytes.NewBufferString("es"))
	request.Header.Set("Authorization", "Bearer access-token")
	request.Header.Set("Content-Range", "not-a-range")
	response := httptest.NewRecorder()
	service.fileHandler().ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, body = %q", response.Code, response.Body.String())
	}
}

func TestHTTPUploadRejectsContentLengthMismatch(t *testing.T) {
	controller := gomock.NewController(t)
	drives := drive.NewMockService(controller)
	users := user.NewMockService(controller)
	users.EXPECT().Current(gomock.Any(), "access-token").Return(usermodel.User{Model: db.Model{ID: 7}}, nil)
	service := &Service{drive: drives, users: users}
	request := httptest.NewRequest(http.MethodPut, "/files/uploads/99", bytes.NewBufferString("e"))
	request.Header.Set("Authorization", "Bearer access-token")
	request.Header.Set("Content-Range", "bytes 3-4/5")
	response := httptest.NewRecorder()
	service.fileHandler().ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, body = %q", response.Code, response.Body.String())
	}
}

func TestHTTPUploadRequiresContentLength(t *testing.T) {
	controller := gomock.NewController(t)
	drives := drive.NewMockService(controller)
	users := user.NewMockService(controller)
	users.EXPECT().Current(gomock.Any(), "access-token").Return(usermodel.User{Model: db.Model{ID: 7}}, nil)
	service := &Service{drive: drives, users: users}
	request := httptest.NewRequest(http.MethodPut, "/files/uploads/99", bytes.NewBufferString("notes"))
	request.ContentLength = -1
	request.Header.Set("Authorization", "Bearer access-token")
	response := httptest.NewRecorder()
	service.fileHandler().ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, body = %q", response.Code, response.Body.String())
	}
}

func TestHTTPUploadReportsIncompleteAsRetryableConflict(t *testing.T) {
	controller := gomock.NewController(t)
	drives := drive.NewMockService(controller)
	users := user.NewMockService(controller)
	users.EXPECT().Current(gomock.Any(), "access-token").Return(usermodel.User{Model: db.Model{ID: 7}}, nil)
	drives.EXPECT().UploadContent(gomock.Any(), int64(7), int64(99), uint64(0), uint64(0), uint64(0), int64(2), gomock.Any()).Return(drive.ErrUploadIncomplete)
	service := &Service{drive: drives, users: users}
	request := httptest.NewRequest(http.MethodPut, "/files/uploads/99", bytes.NewBufferString("no"))
	request.Header.Set("Authorization", "Bearer access-token")
	response := httptest.NewRecorder()
	service.fileHandler().ServeHTTP(response, request)
	if response.Code != http.StatusConflict {
		t.Fatalf("status = %d, body = %q", response.Code, response.Body.String())
	}
}

func TestHTTPDownloadSupportsRange(t *testing.T) {
	controller := gomock.NewController(t)
	drives := drive.NewMockService(controller)
	users := user.NewMockService(controller)
	now := time.Date(2026, 12, 4, 11, 0, 0, 0, time.UTC)
	signer := newFileURLSigner("test-secret-at-least-thirty-two-bytes")
	signer.now = func() time.Time { return now }
	content := []byte("syncnest")
	digest := sha256.Sum256(content)
	users.EXPECT().Current(gomock.Any(), "access-token").Return(usermodel.User{Model: db.Model{ID: 7}}, nil)
	drives.EXPECT().OpenDownload(gomock.Any(), int64(7), int64(22), uint64(3)).Return(model.Entry{
		Model: db.Model{ID: 22, UpdatedAt: now}, Name: "notes.txt", MediaType: "text/plain",
		Size: uint64(len(content)), Revision: 3, ContentHash: hex.EncodeToString(digest[:]),
		ClientUpdatedAt: sql.NullTime{Time: now, Valid: true},
	}, &readSeekCloser{Reader: bytes.NewReader(content)}, nil)

	downloadURL, _ := signer.signDownload(7, 22, 3)
	request := httptest.NewRequest(http.MethodGet, downloadURL, nil)
	request.Header.Set("Authorization", "Bearer access-token")
	request.Header.Set("Range", "bytes=2-5")
	response := httptest.NewRecorder()
	(&Service{drive: drives, users: users, signer: signer}).fileHandler().ServeHTTP(response, request)
	if response.Code != http.StatusPartialContent || response.Body.String() != "ncne" {
		t.Fatalf("status = %d, body = %q, headers = %#v", response.Code, response.Body.String(), response.Header())
	}
}

type readSeekCloser struct {
	*bytes.Reader
}

func (*readSeekCloser) Close() error { return nil }

func newDesktopClient(t *testing.T, service desktopv1.DesktopServiceHandler) desktopv1.DesktopServiceClient {
	t.Helper()
	server := connect.NewServer()
	desktopv1.RegisterDesktopServiceHandler(server, service)
	return desktopv1.NewDesktopServiceClient(connect.NewClient(connectinprocess.New(server)))
}
