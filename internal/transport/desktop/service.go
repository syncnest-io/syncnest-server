package desktop

import (
	"context"
	"errors"
	"math"
	"strconv"
	"strings"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/samber/do/v2"

	"github.com/syncnest-io/syncnest-server/internal/config"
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
	signer  fileURLSigner
}

func Init(i do.Injector, profile server.Profile) {
	do.Provide(i, func(i do.Injector) (*Service, error) {
		return New(i, profile)
	})
	do.Provide(i, func(i do.Injector) (desktopv1.DesktopServiceHandler, error) {
		return do.Invoke[*Service](i)
	})
	do.Provide(i, func(i do.Injector) (desktopv1.DirectoryServiceHandler, error) {
		return do.Invoke[*Service](i)
	})
	do.Provide(i, func(i do.Injector) (desktopv1.DesktopAuthServiceHandler, error) {
		return NewAuth(i)
	})
	do.Provide(i, func(i do.Injector) (server.DesktopFileRoutes, error) {
		service, err := do.Invoke[*Service](i)
		if err != nil {
			return server.DesktopFileRoutes{}, err
		}
		return server.DesktopFileRoutes{Handler: service.fileHandler()}, nil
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
	cfg := do.MustInvoke[config.Config](i)
	return &Service{
		profile: profile,
		drive:   driveService,
		users:   users,
		signer:  newFileURLSigner(cfg.Auth.JWTSecret),
	}, nil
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
		KeyEnvelope:     request.GetKeyEnvelope(),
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

	if request.GetEncryptionVersion() != 1 {
		visible := folders[:0]
		for _, summary := range folders {
			if len(summary.Folder.KeyEnvelope) == 0 {
				visible = append(visible, summary)
			}
		}
		folders = visible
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
		EncryptionVersion: 1,
		Folders:           make([]*desktopv1.Folder, 0, end-offset),
		TotalCount:        int64(len(folders)),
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
	ctx = drivemodel.WithEncryptionVersion(ctx, request.GetEncryptionVersion())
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
	ctx = drivemodel.WithEncryptionVersion(ctx, request.GetEncryptionVersion())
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

func (s *Service) ListEntryChanges(ctx context.Context, request *desktopv1.ListEntryChangesRequest) (*desktopv1.ListEntryChangesResponse, error) {
	currentUser, err := s.users.Current(ctx, bearerToken(ctx))
	if errors.Is(err, user.ErrInvalidSession) {
		return nil, connect.NewError(connect.CodeUnauthenticated, "authentication required")
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "user lookup failed")
	}
	folderID, err := parseID(request.GetFolderId())
	if err != nil || folderID == 0 || request.GetAfterSequence() > math.MaxInt64 {
		return nil, connect.NewError(connect.CodeInvalidArgument, "invalid folder ID or change cursor")
	}

	page, err := s.drive.ListEntryChanges(
		ctx, currentUser.ID, folderID, request.GetAfterSequence(), request.GetPageSize(),
	)
	if errors.Is(err, drive.ErrFolderNotFound) {
		return nil, connect.NewError(connect.CodeNotFound, "folder not found")
	}
	if errors.Is(err, drive.ErrInvalidFolder) {
		return nil, connect.NewError(connect.CodeInvalidArgument, err.Error())
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "entry change listing failed")
	}

	response := &desktopv1.ListEntryChangesResponse{
		Changes:      make([]*desktopv1.EntryChange, 0, len(page.Changes)),
		NextSequence: page.NextSequence,
		HasMore:      page.HasMore,
	}
	for _, change := range page.Changes {
		response.Changes = append(response.Changes, &desktopv1.EntryChange{
			Sequence: uint64(change.ID), EntryId: strconv.FormatInt(change.EntryID, 10),
			RelativePath: change.RelativePath, Kind: string(change.Kind),
			EntryKind: string(change.EntryKind), Revision: change.Revision,
			ChangedAt:            timestamppb.New(change.ChangedAt),
			PreviousRelativePath: change.PreviousRelativePath,
		})
	}
	return response, nil
}

func (s *Service) GetEntryChangeCursor(ctx context.Context, request *desktopv1.GetEntryChangeCursorRequest) (*desktopv1.GetEntryChangeCursorResponse, error) {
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
	sequence, err := s.drive.LatestEntryChangeCursor(ctx, currentUser.ID, folderID)
	if errors.Is(err, drive.ErrFolderNotFound) {
		return nil, connect.NewError(connect.CodeNotFound, "folder not found")
	}
	if errors.Is(err, drive.ErrInvalidFolder) {
		return nil, connect.NewError(connect.CodeInvalidArgument, err.Error())
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "entry cursor lookup failed")
	}
	return &desktopv1.GetEntryChangeCursorResponse{Sequence: sequence}, nil
}

func (s *Service) MoveEntry(ctx context.Context, request *desktopv1.MoveEntryRequest) (*desktopv1.MoveEntryResponse, error) {
	ctx = drivemodel.WithEncryptionVersion(ctx, request.GetEncryptionVersion())
	currentUser, err := s.users.Current(ctx, bearerToken(ctx))
	if errors.Is(err, user.ErrInvalidSession) {
		return nil, connect.NewError(connect.CodeUnauthenticated, "authentication required")
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "user lookup failed")
	}
	folderID, folderErr := parseID(request.GetFolderId())
	entryID, entryErr := parseID(request.GetEntryId())
	parentID, parentErr := parseID(request.GetParentId())
	if folderErr != nil || entryErr != nil || parentErr != nil ||
		folderID == 0 || entryID == 0 || parentID < 0 || request.GetExpectedRevision() == 0 {
		return nil, connect.NewError(connect.CodeInvalidArgument, "invalid folder, entry, parent, or revision")
	}
	entry, err := s.drive.MoveEntry(ctx, drivemodel.MoveEntryParams{
		OwnerID: currentUser.ID, FolderID: folderID, EntryID: entryID,
		ExpectedRevision: request.GetExpectedRevision(), ParentID: parentID, Name: request.GetName(),
	})
	switch {
	case errors.Is(err, drive.ErrEntryNotFound), errors.Is(err, drive.ErrDirectoryNotFound), errors.Is(err, drive.ErrFolderNotFound):
		return nil, connect.NewError(connect.CodeNotFound, "entry not found")
	case errors.Is(err, drive.ErrEntryExists):
		return nil, connect.NewError(connect.CodeAlreadyExists, "destination name already exists")
	case errors.Is(err, drive.ErrRevisionConflict):
		return nil, connect.NewError(connect.CodeAborted, "entry revision changed")
	case errors.Is(err, drive.ErrInvalidFolder):
		return nil, connect.NewError(connect.CodeInvalidArgument, err.Error())
	case err != nil:
		return nil, connect.NewError(connect.CodeInternal, "entry move failed")
	}
	return &desktopv1.MoveEntryResponse{Entry: entryToProto(entry)}, nil
}

func (s *Service) DeleteEntry(ctx context.Context, request *desktopv1.DeleteEntryRequest) (*desktopv1.DeleteEntryResponse, error) {
	ctx = drivemodel.WithEncryptionVersion(ctx, request.GetEncryptionVersion())
	currentUser, err := s.users.Current(ctx, bearerToken(ctx))
	if errors.Is(err, user.ErrInvalidSession) {
		return nil, connect.NewError(connect.CodeUnauthenticated, "authentication required")
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "user lookup failed")
	}
	folderID, folderErr := parseID(request.GetFolderId())
	entryID, entryErr := parseID(request.GetEntryId())
	if folderErr != nil || entryErr != nil || folderID == 0 || entryID == 0 || request.GetExpectedRevision() == 0 {
		return nil, connect.NewError(connect.CodeInvalidArgument, "invalid folder, entry, or revision")
	}
	if err := s.drive.DeleteEntry(ctx, currentUser.ID, folderID, entryID, request.GetExpectedRevision()); err != nil {
		switch {
		case errors.Is(err, drive.ErrEntryNotFound), errors.Is(err, drive.ErrFolderNotFound):
			return nil, connect.NewError(connect.CodeNotFound, "entry not found")
		case errors.Is(err, drive.ErrInvalidFolder):
			return nil, connect.NewError(connect.CodeInvalidArgument, err.Error())
		case errors.Is(err, drive.ErrRevisionConflict):
			return nil, connect.NewError(connect.CodeAborted, "entry revision conflict")
		default:
			return nil, connect.NewError(connect.CodeInternal, "entry deletion failed")
		}
	}
	return &desktopv1.DeleteEntryResponse{}, nil
}

func (s *Service) DeleteFolder(ctx context.Context, request *desktopv1.DeleteFolderRequest) (*desktopv1.DeleteFolderResponse, error) {
	ctx = drivemodel.WithEncryptionVersion(ctx, request.GetEncryptionVersion())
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

func (s *Service) RotateFolderKey(ctx context.Context, request *desktopv1.RotateFolderKeyRequest) (*desktopv1.RotateFolderKeyResponse, error) {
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
	folder, err := s.drive.RotateFolderKey(ctx, currentUser.ID, folderID, request.GetExpectedRevision(), request.GetKeyEnvelope())
	switch {
	case errors.Is(err, drive.ErrFolderNotFound):
		return nil, connect.NewError(connect.CodeNotFound, "folder not found")
	case errors.Is(err, drive.ErrInvalidFolder):
		return nil, connect.NewError(connect.CodeInvalidArgument, err.Error())
	case errors.Is(err, drive.ErrRevisionConflict):
		return nil, connect.NewError(connect.CodeAborted, "folder revision conflict")
	case err != nil:
		return nil, connect.NewError(connect.CodeInternal, "folder key rotation failed")
	}
	return &desktopv1.RotateFolderKeyResponse{Folder: folderToProto(folder)}, nil
}

func (s *Service) PrepareUpload(ctx context.Context, request *desktopv1.PrepareUploadRequest) (*desktopv1.PrepareUploadResponse, error) {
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
	expectedEntryID, err := parseID(request.GetExpectedEntryId())
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, "invalid expected entry ID")
	}
	modifiedAt := time.Time{}
	if request.GetModifiedAt() != nil {
		if err := request.GetModifiedAt().CheckValid(); err != nil {
			return nil, connect.NewError(connect.CodeInvalidArgument, "invalid modified time")
		}
		modifiedAt = request.GetModifiedAt().AsTime()
	}

	if len(request.GetEncryptedMetadata()) > 0 {
		ctx = drivemodel.WithEncryptionVersion(ctx, 1)
	}
	session, err := s.drive.PrepareUpload(ctx, drivemodel.PrepareUploadParams{
		EncryptedMetadata:   request.GetEncryptedMetadata(),
		OwnerID:             currentUser.ID,
		FolderID:            folderID,
		ParentID:            parentID,
		Name:                request.GetName(),
		MediaType:           request.GetMediaType(),
		ExpectedSize:        request.GetSize(),
		ExpectedChecksum:    request.GetContentHash(),
		ExpectedEntryID:     expectedEntryID,
		ExpectedRevision:    request.GetExpectedRevision(),
		ExpectedContentHash: request.GetExpectedContentHash(),
		ClientUpdatedAt:     modifiedAt,
	})
	if errors.Is(err, drive.ErrInvalidUpload) {
		return nil, connect.NewError(connect.CodeInvalidArgument, err.Error())
	}
	if errors.Is(err, drive.ErrEntryExists) {
		return nil, connect.NewError(connect.CodeAlreadyExists, "an entry with this name already exists")
	}
	if errors.Is(err, drive.ErrRevisionConflict) {
		return nil, connect.NewError(connect.CodeAborted, "the remote file changed; refresh before uploading")
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "upload preparation failed")
	}
	receivedSize := session.ReceivedSize
	if receivedSize > session.ExpectedSize {
		receivedSize = session.ExpectedSize
	}
	return &desktopv1.PrepareUploadResponse{
		UploadId:      strconv.FormatInt(session.ID, 10),
		UploadUrl:     "/files/uploads/" + strconv.FormatInt(session.ID, 10),
		ExpiresAt:     timestamppb.New(session.ExpiresAt),
		UploadSkipped: session.Status == drivemodel.UploadStatusCompleting && session.TemporaryKey != "" && !session.StorageCreated,
		ReceivedSize:  receivedSize,
	}, nil
}

func (s *Service) CompleteUpload(ctx context.Context, request *desktopv1.CompleteUploadRequest) (*desktopv1.CompleteUploadResponse, error) {
	currentUser, err := s.users.Current(ctx, bearerToken(ctx))
	if errors.Is(err, user.ErrInvalidSession) {
		return nil, connect.NewError(connect.CodeUnauthenticated, "authentication required")
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "user lookup failed")
	}
	uploadID, err := parseID(request.GetUploadId())
	if err != nil || uploadID == 0 {
		return nil, connect.NewError(connect.CodeInvalidArgument, "invalid upload ID")
	}
	entry, err := s.drive.CompleteUpload(ctx, currentUser.ID, uploadID)
	switch {
	case errors.Is(err, drive.ErrUploadNotFound):
		return nil, connect.NewError(connect.CodeNotFound, "upload session not found")
	case errors.Is(err, drive.ErrUploadExpired):
		return nil, connect.NewError(connect.CodeDeadlineExceeded, "upload session expired")
	case errors.Is(err, drive.ErrUploadState):
		return nil, connect.NewError(connect.CodeFailedPrecondition, "upload content is not ready")
	case errors.Is(err, drive.ErrRevisionConflict):
		return nil, connect.NewError(connect.CodeAborted, "the remote file changed; refresh before uploading")
	case err != nil:
		return nil, connect.NewError(connect.CodeInternal, "file upload completion failed")
	}
	return &desktopv1.CompleteUploadResponse{Entry: entryToProto(entry)}, nil
}

func (s *Service) AbortUpload(ctx context.Context, request *desktopv1.AbortUploadRequest) (*desktopv1.AbortUploadResponse, error) {
	currentUser, err := s.users.Current(ctx, bearerToken(ctx))
	if errors.Is(err, user.ErrInvalidSession) {
		return nil, connect.NewError(connect.CodeUnauthenticated, "authentication required")
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "user lookup failed")
	}
	uploadID, err := parseID(request.GetUploadId())
	if err != nil || uploadID == 0 {
		return nil, connect.NewError(connect.CodeInvalidArgument, "invalid upload ID")
	}
	err = s.drive.AbortUpload(ctx, currentUser.ID, uploadID)
	switch {
	case errors.Is(err, drive.ErrUploadNotFound):
		return nil, connect.NewError(connect.CodeNotFound, "upload session not found")
	case errors.Is(err, drive.ErrUploadState):
		return nil, connect.NewError(connect.CodeFailedPrecondition, "completed upload cannot be aborted")
	case err != nil:
		return nil, connect.NewError(connect.CodeInternal, "upload abort failed")
	}
	return &desktopv1.AbortUploadResponse{}, nil
}

func (s *Service) PrepareDownload(ctx context.Context, request *desktopv1.PrepareDownloadRequest) (*desktopv1.PrepareDownloadResponse, error) {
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
	entry, err := s.drive.ResolveDownload(ctx, currentUser.ID, folderID, request.GetRelativePath())
	switch {
	case errors.Is(err, drive.ErrFolderNotFound), errors.Is(err, drive.ErrDirectoryNotFound):
		return nil, connect.NewError(connect.CodeNotFound, "file not found")
	case errors.Is(err, drive.ErrInvalidFolder):
		return nil, connect.NewError(connect.CodeInvalidArgument, err.Error())
	case err != nil:
		return nil, connect.NewError(connect.CodeInternal, "download preparation failed")
	}
	downloadURL, expiresAt := s.signer.signDownload(currentUser.ID, entry.ID, entry.Revision)
	return &desktopv1.PrepareDownloadResponse{
		Entry: entryToProto(entry), DownloadUrl: downloadURL, ExpiresAt: timestamppb.New(expiresAt),
	}, nil
}

func (s *Service) PutBlobVariant(ctx context.Context, request *desktopv1.PutBlobVariantRequest) (*desktopv1.PutBlobVariantResponse, error) {
	ctx = drivemodel.WithEncryptionVersion(ctx, request.GetEncryptionVersion())
	currentUser, err := s.users.Current(ctx, bearerToken(ctx))
	if errors.Is(err, user.ErrInvalidSession) {
		return nil, connect.NewError(connect.CodeUnauthenticated, "authentication required")
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "user lookup failed")
	}
	entryID, err := parseID(request.GetEntryId())
	if err != nil || entryID == 0 {
		return nil, connect.NewError(connect.CodeInvalidArgument, "invalid entry ID")
	}
	variant, err := s.drive.PutBlobVariant(ctx, currentUser.ID, drivemodel.PutBlobVariantParams{
		EntryID: entryID, EntryRevision: request.GetEntryRevision(), Variant: request.GetVariant(),
		Content: request.GetContent(), ContentHash: request.GetContentHash(), MediaType: request.GetMediaType(),
		Width: request.GetWidth(), Height: request.GetHeight(),
	})
	switch {
	case errors.Is(err, drive.ErrEntryNotFound):
		return nil, connect.NewError(connect.CodeNotFound, "entry not found")
	case errors.Is(err, drive.ErrInvalidBlobVariant), errors.Is(err, drive.ErrChecksumMismatch):
		return nil, connect.NewError(connect.CodeInvalidArgument, "invalid blob variant")
	case err != nil:
		return nil, connect.NewError(connect.CodeInternal, "blob variant upload failed")
	}
	return &desktopv1.PutBlobVariantResponse{
		Variant: variant.Variant, MediaType: variant.MediaType,
		Width: variant.Width, Height: variant.Height,
	}, nil
}

func (s *Service) GetBlobVariant(ctx context.Context, request *desktopv1.GetBlobVariantRequest) (*desktopv1.GetBlobVariantResponse, error) {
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
	variant, err := s.drive.GetBlobVariant(ctx, currentUser.ID, folderID, request.GetRelativePath(), request.GetVariant())
	switch {
	case errors.Is(err, drive.ErrBlobVariantNotFound), errors.Is(err, drive.ErrEntryNotFound),
		errors.Is(err, drive.ErrFolderNotFound), errors.Is(err, drive.ErrDirectoryNotFound):
		return nil, connect.NewError(connect.CodeNotFound, "blob variant not found")
	case errors.Is(err, drive.ErrInvalidBlobVariant), errors.Is(err, drive.ErrInvalidFolder):
		return nil, connect.NewError(connect.CodeInvalidArgument, "invalid blob variant request")
	case err != nil:
		return nil, connect.NewError(connect.CodeInternal, "blob variant read failed")
	}
	return &desktopv1.GetBlobVariantResponse{
		Content: variant.Content, Variant: variant.Variant, MediaType: variant.MediaType,
		Width: variant.Width, Height: variant.Height,
	}, nil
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
	return bearerTokenFromAuthorization(callInfo.RequestHeader().Get("Authorization"))
}

func bearerTokenFromAuthorization(authorization string) string {
	authorization = strings.TrimSpace(authorization)
	scheme, token, ok := strings.Cut(authorization, " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return ""
	}
	return strings.TrimSpace(token)
}

func entryToProto(entry drivemodel.Entry) *desktopv1.DriveEntry {
	response := &desktopv1.DriveEntry{
		EncryptedMetadata: entry.EncryptedMetadata,
		Id:                strconv.FormatInt(entry.ID, 10),
		FolderId:          strconv.FormatInt(entry.FolderID, 10),
		ParentId:          strconv.FormatInt(entry.ParentID, 10),
		Name:              entry.Name,
		Size:              entry.Size,
		MediaType:         entry.MediaType,
		Revision:          entry.Revision,
		ContentHash:       entry.ContentHash,
		Kind:              string(entry.Kind),
	}
	if entry.ClientUpdatedAt.Valid {
		response.ModifiedAt = timestamppb.New(entry.ClientUpdatedAt.Time)
	}
	return response
}

func folderToProto(folder drivemodel.Folder) *desktopv1.Folder {
	response := &desktopv1.Folder{
		KeyEnvelope: folder.KeyEnvelope,
		Id:          strconv.FormatInt(folder.ID, 10),
		Name:        folder.Name,
		Revision:    folder.Revision,
	}
	if folder.ClientUpdatedAt.Valid {
		response.ModifiedAt = timestamppb.New(folder.ClientUpdatedAt.Time)
	} else if !folder.UpdatedAt.IsZero() {
		response.ModifiedAt = timestamppb.New(folder.UpdatedAt)
	}
	return response
}
