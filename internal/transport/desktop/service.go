package desktop

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/samber/do/v2"

	"github.com/syncnest-io/syncnest-server/internal/module/drive"
	drivemodel "github.com/syncnest-io/syncnest-server/internal/module/drive/model"
	"github.com/syncnest-io/syncnest-server/internal/module/user"
	"github.com/syncnest-io/syncnest-server/internal/server"
	authv1 "github.com/syncnest-io/syncnest-server/pkg/proto/syncnest/desktop/v1/auth"
	drivev1 "github.com/syncnest-io/syncnest-server/pkg/proto/syncnest/desktop/v1/drive"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type Service struct {
	profile server.Profile
	drive   drive.Service
	users   user.Service
}

func Init(i do.Injector, profile server.Profile) {
	do.Provide(i, func(i do.Injector) (drivev1.DesktopServiceHandler, error) {
		return New(i, profile)
	})
	do.Provide(i, func(i do.Injector) (authv1.DesktopAuthServiceHandler, error) {
		return NewAuth(i)
	})
}

func New(i do.Injector, profile server.Profile) (drivev1.DesktopServiceHandler, error) {
	driveService, err := do.Invoke[drive.Service](i)
	if err != nil {
		return nil, err
	}
	users, err := do.Invoke[user.Service](i)
	if err != nil {
		return nil, err
	}
	return &Service{profile: profile, drive: driveService, users: users}, nil
}

func (s *Service) Ping(context.Context, *drivev1.PingRequest) (*drivev1.PingResponse, error) {
	return &drivev1.PingResponse{
		ServiceName:   "syncnest-desktop",
		ServerVersion: s.profile.Version,
		ServerTime:    timestamppb.New(time.Now()),
	}, nil
}

func (s *Service) AddFolder(ctx context.Context, request *drivev1.AddFolderRequest) (*drivev1.AddFolderResponse, error) {
	currentUser, err := s.users.Current(ctx, bearerToken(ctx))
	if errors.Is(err, user.ErrInvalidSession) {
		return nil, connect.NewError(connect.CodeUnauthenticated, "authentication required")
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "user lookup failed")
	}
	modifiedAt := time.Time{}
	if request.GetModifiedAt() != nil {
		if err := request.GetModifiedAt().CheckValid(); err != nil {
			return nil, connect.NewError(connect.CodeInvalidArgument, "invalid modified time")
		}
		modifiedAt = request.GetModifiedAt().AsTime()
	}

	folder, err := s.drive.AddFolder(ctx, drivemodel.AddFolderParams{
		OwnerID:         currentUser.ID,
		Name:            request.GetName(),
		ClientUpdatedAt: modifiedAt,
	})
	if errors.Is(err, drive.ErrInvalidFolder) {
		return nil, connect.NewError(connect.CodeInvalidArgument, err.Error())
	}
	if errors.Is(err, drive.ErrEntryExists) {
		return nil, connect.NewError(connect.CodeAlreadyExists, "an entry with this name already exists")
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "folder creation failed")
	}
	return &drivev1.AddFolderResponse{Folder: folderToProto(folder)}, nil
}

func (s *Service) AddDirectory(ctx context.Context, request *drivev1.AddDirectoryRequest) (*drivev1.AddDirectoryResponse, error) {
	currentUser, err := s.users.Current(ctx, bearerToken(ctx))
	if errors.Is(err, user.ErrInvalidSession) {
		return nil, connect.NewError(connect.CodeUnauthenticated, "authentication required")
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "user lookup failed")
	}
	folderID, err := parseID(request.GetFolderId())
	if err != nil || folderID == 0 {
		return nil, connect.NewError(connect.CodeInvalidArgument, "invalid folder ID")
	}
	parentID, err := parseID(request.GetParentId())
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, "invalid parent ID")
	}
	modifiedAt := time.Time{}
	if request.GetModifiedAt() != nil {
		if err := request.GetModifiedAt().CheckValid(); err != nil {
			return nil, connect.NewError(connect.CodeInvalidArgument, "invalid modified time")
		}
		modifiedAt = request.GetModifiedAt().AsTime()
	}

	entry, err := s.drive.AddDirectory(ctx, drivemodel.AddDirectoryParams{
		OwnerID:         currentUser.ID,
		FolderID:        folderID,
		ParentID:        parentID,
		Name:            request.GetName(),
		ClientUpdatedAt: modifiedAt,
	})
	if errors.Is(err, drive.ErrInvalidFolder) {
		return nil, connect.NewError(connect.CodeInvalidArgument, err.Error())
	}
	if errors.Is(err, drive.ErrEntryExists) {
		return nil, connect.NewError(connect.CodeAlreadyExists, "an entry with this name already exists")
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "directory creation failed")
	}
	return &drivev1.AddDirectoryResponse{Entry: entryToProto(entry)}, nil
}

func (s *Service) ListDirectory(ctx context.Context, request *drivev1.ListDirectoryRequest) (*drivev1.ListDirectoryResponse, error) {
	currentUser, err := s.users.Current(ctx, bearerToken(ctx))
	if errors.Is(err, user.ErrInvalidSession) {
		return nil, connect.NewError(connect.CodeUnauthenticated, "authentication required")
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "user lookup failed")
	}
	folderID, err := parseID(request.GetFolderId())
	if err != nil || folderID == 0 {
		return nil, connect.NewError(connect.CodeInvalidArgument, "invalid folder ID")
	}

	entries, err := s.drive.ListDirectory(ctx, currentUser.ID, folderID, request.GetRelativePath())
	if errors.Is(err, drive.ErrFolderNotFound) || errors.Is(err, drive.ErrDirectoryNotFound) {
		return nil, connect.NewError(connect.CodeNotFound, "directory not found")
	}
	if errors.Is(err, drive.ErrInvalidFolder) {
		return nil, connect.NewError(connect.CodeInvalidArgument, err.Error())
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "directory listing failed")
	}
	response := &drivev1.ListDirectoryResponse{Entries: make([]*drivev1.DriveEntry, 0, len(entries))}
	for _, entry := range entries {
		response.Entries = append(response.Entries, entryToProto(entry))
	}
	return response, nil
}

func (s *Service) DeleteFolder(ctx context.Context, request *drivev1.DeleteFolderRequest) (*drivev1.DeleteFolderResponse, error) {
	currentUser, err := s.users.Current(ctx, bearerToken(ctx))
	if errors.Is(err, user.ErrInvalidSession) {
		return nil, connect.NewError(connect.CodeUnauthenticated, "authentication required")
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "user lookup failed")
	}
	folderID, err := parseID(request.GetFolderId())
	if err != nil || folderID == 0 {
		return nil, connect.NewError(connect.CodeInvalidArgument, "invalid folder ID")
	}
	if err := s.drive.DeleteFolder(ctx, currentUser.ID, folderID); err != nil {
		switch {
		case errors.Is(err, drive.ErrFolderNotFound):
			return nil, connect.NewError(connect.CodeNotFound, "folder not found")
		case errors.Is(err, drive.ErrInvalidFolder):
			return nil, connect.NewError(connect.CodeInvalidArgument, err.Error())
		default:
			return nil, connect.NewError(connect.CodeInternal, "folder deletion failed")
		}
	}
	return &drivev1.DeleteFolderResponse{}, nil
}

func (s *Service) UploadFile(ctx context.Context, stream drivev1.DesktopServiceUploadFileServerStream) (*drivev1.UploadFileResponse, error) {
	currentUser, err := s.users.Current(ctx, bearerToken(ctx))
	if errors.Is(err, user.ErrInvalidSession) {
		return nil, connect.NewError(connect.CodeUnauthenticated, "authentication required")
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "user lookup failed")
	}

	first, err := stream.Receive()
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, "file metadata is required")
	}
	metadata := first.GetMetadata()
	if metadata == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, "file metadata must be the first message")
	}
	folderID, err := parseID(metadata.GetFolderId())
	if err != nil || folderID == 0 {
		return nil, connect.NewError(connect.CodeInvalidArgument, "invalid folder ID")
	}
	parentID, err := parseID(metadata.GetParentId())
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, "invalid parent ID")
	}
	modifiedAt := time.Time{}
	if metadata.GetModifiedAt() != nil {
		if err := metadata.GetModifiedAt().CheckValid(); err != nil {
			return nil, connect.NewError(connect.CodeInvalidArgument, "invalid modified time")
		}
		modifiedAt = metadata.GetModifiedAt().AsTime()
	}

	entry, err := s.drive.UploadFile(ctx, drivemodel.UploadFileParams{
		OwnerID:          currentUser.ID,
		FolderID:         folderID,
		ParentID:         parentID,
		Name:             metadata.GetName(),
		MediaType:        metadata.GetMediaType(),
		ExpectedSize:     metadata.GetSize(),
		ExpectedChecksum: metadata.GetContentHash(),
		ClientUpdatedAt:  modifiedAt,
		Content:          &uploadStreamReader{stream: stream},
	})
	if errors.Is(err, drive.ErrInvalidUpload) || errors.Is(err, drive.ErrChecksumMismatch) {
		return nil, connect.NewError(connect.CodeInvalidArgument, err.Error())
	}
	if errors.Is(err, drive.ErrEntryExists) {
		return nil, connect.NewError(connect.CodeAlreadyExists, "an entry with this name already exists")
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "file upload failed")
	}
	return &drivev1.UploadFileResponse{Entry: entryToProto(entry)}, nil
}

type uploadStreamReader struct {
	stream  drivev1.DesktopServiceUploadFileServerStream
	pending []byte
}

func (r *uploadStreamReader) Read(destination []byte) (int, error) {
	for len(r.pending) == 0 {
		request, err := r.stream.Receive()
		if err != nil {
			return 0, err
		}
		switch payload := request.GetPayload().(type) {
		case *drivev1.UploadFileRequest_Chunk:
			r.pending = payload.Chunk
		case *drivev1.UploadFileRequest_Metadata:
			return 0, fmt.Errorf("%w: metadata may only be sent once", drive.ErrInvalidUpload)
		default:
			return 0, fmt.Errorf("%w: upload message is empty", drive.ErrInvalidUpload)
		}
	}
	read := copy(destination, r.pending)
	r.pending = r.pending[read:]
	return read, nil
}

func parseID(value string) (int64, error) {
	if strings.TrimSpace(value) == "" {
		return 0, nil
	}
	id, err := strconv.ParseInt(value, 10, 64)
	if err != nil || id < 0 {
		return 0, errors.New("invalid ID")
	}
	return id, nil
}

func bearerToken(ctx context.Context) string {
	callInfo, ok := connect.CallInfoForServerContext(ctx)
	if !ok {
		return ""
	}
	authorization := strings.TrimSpace(callInfo.RequestHeader().Get("Authorization"))
	scheme, token, ok := strings.Cut(authorization, " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return ""
	}
	return strings.TrimSpace(token)
}

func entryToProto(entry drivemodel.Entry) *drivev1.DriveEntry {
	response := &drivev1.DriveEntry{
		Id:        strconv.FormatInt(entry.ID, 10),
		FolderId:  strconv.FormatInt(entry.FolderID, 10),
		ParentId:  strconv.FormatInt(entry.ParentID, 10),
		Name:      entry.Name,
		Size:      entry.Size,
		MediaType: entry.MediaType,
		Revision:  entry.Revision,
	}
	if entry.ClientUpdatedAt.Valid {
		response.ModifiedAt = timestamppb.New(entry.ClientUpdatedAt.Time)
	}
	return response
}

func folderToProto(folder drivemodel.Folder) *drivev1.Folder {
	response := &drivev1.Folder{
		Id:       strconv.FormatInt(folder.ID, 10),
		Name:     folder.Name,
		Revision: folder.Revision,
	}
	if folder.ClientUpdatedAt.Valid {
		response.ModifiedAt = timestamppb.New(folder.ClientUpdatedAt.Time)
	}
	return response
}

var _ io.Reader = (*uploadStreamReader)(nil)
