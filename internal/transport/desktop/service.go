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
	desktopv1 "github.com/syncnest-io/syncnest-server/pkg/proto/syncnest/desktop/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type Service struct {
	profile server.Profile
	drive   drive.Service
	users   user.Service
}

func Init(i do.Injector, profile server.Profile) {
	do.Provide(i, func(i do.Injector) (desktopv1.DesktopServiceHandler, error) {
		return New(i, profile)
	})
	do.Provide(i, func(i do.Injector) (desktopv1.DirectoryServiceHandler, error) {
		return New(i, profile)
	})
	do.Provide(i, func(i do.Injector) (desktopv1.DesktopAuthServiceHandler, error) {
		return NewAuth(i)
	})
}

func New(i do.Injector, profile server.Profile) (*Service, error) {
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

func (s *Service) Ping(context.Context, *desktopv1.PingRequest) (*desktopv1.PingResponse, error) {
	return &desktopv1.PingResponse{
		ServiceName:   "syncnest-desktop",
		ServerVersion: s.profile.Version,
		ServerTime:    timestamppb.New(time.Now()),
	}, nil
}

func (s *Service) AddFolder(ctx context.Context, request *desktopv1.AddFolderRequest) (*desktopv1.AddFolderResponse, error) {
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
	return &desktopv1.AddFolderResponse{Folder: folderToProto(folder)}, nil
}

func (s *Service) ListFolders(ctx context.Context, request *desktopv1.ListFoldersRequest) (*desktopv1.ListFoldersResponse, error) {
	if request.GetParentId() != "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, "synchronization folders are roots")
	}
	currentUser, err := s.users.Current(ctx, bearerToken(ctx))
	if errors.Is(err, user.ErrInvalidSession) {
		return nil, connect.NewError(connect.CodeUnauthenticated, "authentication required")
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "user lookup failed")
	}
	folders, err := s.drive.ListRootFolders(ctx, currentUser.ID)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "folder list failed")
	}

	pageSize := int(request.GetPageSize())
	if pageSize <= 0 || pageSize > 200 {
		pageSize = 100
	}
	offset := 0
	if request.GetPageToken() != "" {
		offset, err = strconv.Atoi(request.GetPageToken())
		if err != nil || offset < 0 || offset > len(folders) {
			return nil, connect.NewError(connect.CodeInvalidArgument, "invalid page token")
		}
	}
	end := min(offset+pageSize, len(folders))
	response := &desktopv1.ListFoldersResponse{
		Folders:    make([]*desktopv1.Folder, 0, end-offset),
		TotalCount: int64(len(folders)),
	}
	for _, summary := range folders[offset:end] {
		response.Folders = append(response.Folders, folderToProto(summary.Folder))
	}
	if end < len(folders) {
		response.NextPageToken = strconv.Itoa(end)
	}
	return response, nil
}

func (s *Service) RenameFolder(ctx context.Context, request *desktopv1.RenameFolderRequest) (*desktopv1.RenameFolderResponse, error) {
	currentUser, err := s.users.Current(ctx, bearerToken(ctx))
	if errors.Is(err, user.ErrInvalidSession) {
		return nil, connect.NewError(connect.CodeUnauthenticated, "authentication required")
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "user lookup failed")
	}
	folderID, err := parseID(request.GetFolderId())
	if err != nil || folderID == 0 || request.GetExpectedRevision() == 0 {
		return nil, connect.NewError(connect.CodeInvalidArgument, "invalid folder or revision")
	}
	folder, err := s.drive.RenameFolder(
		ctx,
		currentUser.ID,
		folderID,
		request.GetName(),
		request.GetExpectedRevision(),
	)
	switch {
	case errors.Is(err, drive.ErrInvalidFolder):
		return nil, connect.NewError(connect.CodeInvalidArgument, err.Error())
	case errors.Is(err, drive.ErrEntryExists):
		return nil, connect.NewError(connect.CodeAlreadyExists, "a folder with this name already exists")
	case errors.Is(err, drive.ErrFolderNotFound):
		return nil, connect.NewError(connect.CodeNotFound, "folder not found")
	case errors.Is(err, drive.ErrRevisionConflict):
		return nil, connect.NewError(connect.CodeAborted, "folder revision conflict")
	case err != nil:
		return nil, connect.NewError(connect.CodeInternal, "folder rename failed")
	}
	return &desktopv1.RenameFolderResponse{Folder: folderToProto(folder)}, nil
}

func (s *Service) AddDirectory(ctx context.Context, request *desktopv1.AddDirectoryRequest) (*desktopv1.AddDirectoryResponse, error) {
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
	return &desktopv1.AddDirectoryResponse{Entry: entryToProto(entry)}, nil
}

func (s *Service) ListDirectory(ctx context.Context, request *desktopv1.ListDirectoryRequest) (*desktopv1.ListDirectoryResponse, error) {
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
	response := &desktopv1.ListDirectoryResponse{Entries: make([]*desktopv1.DriveEntry, 0, len(entries))}
	for _, entry := range entries {
		response.Entries = append(response.Entries, entryToProto(entry))
	}
	return response, nil
}

func (s *Service) DeleteFolder(ctx context.Context, request *desktopv1.DeleteFolderRequest) (*desktopv1.DeleteFolderResponse, error) {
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
	if request.GetExpectedRevision() == 0 {
		return nil, connect.NewError(connect.CodeInvalidArgument, "invalid folder revision")
	}
	if err := s.drive.DeleteFolder(ctx, currentUser.ID, folderID, request.GetExpectedRevision()); err != nil {
		switch {
		case errors.Is(err, drive.ErrFolderNotFound):
			return nil, connect.NewError(connect.CodeNotFound, "folder not found")
		case errors.Is(err, drive.ErrInvalidFolder):
			return nil, connect.NewError(connect.CodeInvalidArgument, err.Error())
		case errors.Is(err, drive.ErrRevisionConflict):
			return nil, connect.NewError(connect.CodeAborted, "folder revision conflict")
		default:
			return nil, connect.NewError(connect.CodeInternal, "folder deletion failed")
		}
	}
	return &desktopv1.DeleteFolderResponse{}, nil
}

func (s *Service) UploadFile(ctx context.Context, stream desktopv1.DesktopServiceUploadFileServerStream) (*desktopv1.UploadFileResponse, error) {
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
	expectedEntryID, err := parseID(metadata.GetExpectedEntryId())
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, "invalid expected entry ID")
	}
	modifiedAt := time.Time{}
	if metadata.GetModifiedAt() != nil {
		if err := metadata.GetModifiedAt().CheckValid(); err != nil {
			return nil, connect.NewError(connect.CodeInvalidArgument, "invalid modified time")
		}
		modifiedAt = metadata.GetModifiedAt().AsTime()
	}

	entry, err := s.drive.UploadFile(ctx, drivemodel.UploadFileParams{
		OwnerID:             currentUser.ID,
		FolderID:            folderID,
		ParentID:            parentID,
		Name:                metadata.GetName(),
		MediaType:           metadata.GetMediaType(),
		ExpectedSize:        metadata.GetSize(),
		ExpectedChecksum:    metadata.GetContentHash(),
		ExpectedEntryID:     expectedEntryID,
		ExpectedRevision:    metadata.GetExpectedRevision(),
		ExpectedContentHash: metadata.GetExpectedContentHash(),
		ClientUpdatedAt:     modifiedAt,
		Content:             &uploadStreamReader{stream: stream},
	})
	if errors.Is(err, drive.ErrInvalidUpload) || errors.Is(err, drive.ErrChecksumMismatch) {
		return nil, connect.NewError(connect.CodeInvalidArgument, err.Error())
	}
	if errors.Is(err, drive.ErrEntryExists) {
		return nil, connect.NewError(connect.CodeAlreadyExists, "an entry with this name already exists")
	}
	if errors.Is(err, drive.ErrRevisionConflict) {
		return nil, connect.NewError(connect.CodeAborted, "the remote file changed; refresh before uploading")
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "file upload failed")
	}
	return &desktopv1.UploadFileResponse{Entry: entryToProto(entry)}, nil
}

func (s *Service) DownloadFile(ctx context.Context, request *desktopv1.DownloadFileRequest, stream desktopv1.DesktopServiceDownloadFileServerStream) error {
	currentUser, err := s.users.Current(ctx, bearerToken(ctx))
	if errors.Is(err, user.ErrInvalidSession) {
		return connect.NewError(connect.CodeUnauthenticated, "authentication required")
	}
	if err != nil {
		return connect.NewError(connect.CodeInternal, "user lookup failed")
	}
	folderID, err := parseID(request.GetFolderId())
	if err != nil || folderID == 0 {
		return connect.NewError(connect.CodeInvalidArgument, "invalid folder ID")
	}

	entry, content, err := s.drive.DownloadFile(ctx, currentUser.ID, folderID, request.GetRelativePath())
	if errors.Is(err, drive.ErrFolderNotFound) || errors.Is(err, drive.ErrDirectoryNotFound) {
		return connect.NewError(connect.CodeNotFound, "file not found")
	}
	if errors.Is(err, drive.ErrInvalidFolder) {
		return connect.NewError(connect.CodeInvalidArgument, err.Error())
	}
	if err != nil {
		return connect.NewError(connect.CodeInternal, "file download failed")
	}
	defer content.Close()

	if err := stream.Send(&desktopv1.DownloadFileResponse{
		Payload: &desktopv1.DownloadFileResponse_Metadata{Metadata: entryToProto(entry)},
	}); err != nil {
		return err
	}
	buffer := make([]byte, 256*1024)
	for {
		read, readErr := content.Read(buffer)
		if read > 0 {
			chunk := append([]byte(nil), buffer[:read]...)
			if err := stream.Send(&desktopv1.DownloadFileResponse{
				Payload: &desktopv1.DownloadFileResponse_Chunk{Chunk: chunk},
			}); err != nil {
				return err
			}
		}
		if errors.Is(readErr, io.EOF) {
			return nil
		}
		if readErr != nil {
			return connect.NewError(connect.CodeInternal, "file download failed")
		}
	}
}

type uploadStreamReader struct {
	stream  desktopv1.DesktopServiceUploadFileServerStream
	pending []byte
}

func (r *uploadStreamReader) Read(destination []byte) (int, error) {
	for len(r.pending) == 0 {
		request, err := r.stream.Receive()
		if err != nil {
			return 0, err
		}
		switch payload := request.GetPayload().(type) {
		case *desktopv1.UploadFileRequest_Chunk:
			r.pending = payload.Chunk
		case *desktopv1.UploadFileRequest_Metadata:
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

func entryToProto(entry drivemodel.Entry) *desktopv1.DriveEntry {
	response := &desktopv1.DriveEntry{
		Id:          strconv.FormatInt(entry.ID, 10),
		FolderId:    strconv.FormatInt(entry.FolderID, 10),
		ParentId:    strconv.FormatInt(entry.ParentID, 10),
		Name:        entry.Name,
		Size:        entry.Size,
		MediaType:   entry.MediaType,
		Revision:    entry.Revision,
		ContentHash: entry.ContentHash,
		Kind:        string(entry.Kind),
	}
	if entry.ClientUpdatedAt.Valid {
		response.ModifiedAt = timestamppb.New(entry.ClientUpdatedAt.Time)
	}
	return response
}

func folderToProto(folder drivemodel.Folder) *desktopv1.Folder {
	response := &desktopv1.Folder{
		Id:       strconv.FormatInt(folder.ID, 10),
		Name:     folder.Name,
		Revision: folder.Revision,
	}
	if folder.ClientUpdatedAt.Valid {
		response.ModifiedAt = timestamppb.New(folder.ClientUpdatedAt.Time)
	} else if !folder.UpdatedAt.IsZero() {
		response.ModifiedAt = timestamppb.New(folder.UpdatedAt)
	}
	return response
}

var _ io.Reader = (*uploadStreamReader)(nil)
