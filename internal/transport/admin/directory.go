package admin

import (
	"context"
	"errors"
	"strconv"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/syncnest-io/syncnest-server/internal/module/drive/model"
	"github.com/syncnest-io/syncnest-server/internal/module/user"
	usermodel "github.com/syncnest-io/syncnest-server/internal/module/user/model"
	syncnestv1 "github.com/syncnest-io/syncnest-server/pkg/proto/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func (s *Service) ListUsers(ctx context.Context, _ *syncnestv1.ListUsersRequest) (*syncnestv1.ListUsersResponse, error) {
	if err := s.requireAdmin(ctx); err != nil {
		return nil, err
	}

	users, err := s.users.List(ctx)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "user list failed")
	}
	response := &syncnestv1.ListUsersResponse{Users: make([]*syncnestv1.UserSummary, 0, len(users))}
	for _, stored := range users {
		summary, summaryErr := s.drives.GetOwnerSummary(ctx, stored.ID)
		if summaryErr != nil {
			return nil, connect.NewError(connect.CodeInternal, "drive summary failed")
		}
		response.Users = append(response.Users, userSummaryToProto(stored, summary))
	}
	return response, nil
}

func (s *Service) ListUserFolders(ctx context.Context, request *syncnestv1.ListUserFoldersRequest) (*syncnestv1.ListUserFoldersResponse, error) {
	if err := s.requireAdmin(ctx); err != nil {
		return nil, err
	}

	ownerID, err := strconv.ParseInt(request.GetUserId(), 10, 64)
	if err != nil || ownerID <= 0 {
		return nil, connect.NewError(connect.CodeInvalidArgument, "invalid user id")
	}
	folders, err := s.drives.ListRootFolders(ctx, ownerID)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "folder list failed")
	}
	response := &syncnestv1.ListUserFoldersResponse{Folders: make([]*syncnestv1.UserFolder, 0, len(folders))}
	for _, folder := range folders {
		response.Folders = append(response.Folders, folderSummaryToProto(folder))
	}
	return response, nil
}

func (s *Service) requireAdmin(ctx context.Context) error {
	currentUser, err := s.users.Current(ctx, bearerToken(ctx))
	if errors.Is(err, user.ErrInvalidSession) {
		return connect.NewError(connect.CodeUnauthenticated, "authentication required")
	}
	if err != nil {
		return connect.NewError(connect.CodeInternal, "user lookup failed")
	}
	if currentUser.Role != usermodel.RoleAdmin {
		return connect.NewError(connect.CodePermissionDenied, "administrator access required")
	}
	return nil
}

func userSummaryToProto(stored usermodel.User, summary model.OwnerSummary) *syncnestv1.UserSummary {
	return &syncnestv1.UserSummary{
		User:                 userToProto(stored),
		FolderCount:          summary.FolderCount,
		FileCount:            summary.FileCount,
		StorageBytes:         summary.StorageBytes,
		CreatedAt:            timestampOrNil(stored.CreatedAt),
		UpdatedAt:            timestampOrNil(stored.UpdatedAt),
		LastContentUpdatedAt: timestampOrNil(summary.LastContentUpdatedAt),
	}
}

func folderSummaryToProto(summary model.FolderSummary) *syncnestv1.UserFolder {
	clientUpdatedAt := (*timestamppb.Timestamp)(nil)
	if summary.Folder.ClientUpdatedAt.Valid {
		clientUpdatedAt = timestampOrNil(summary.Folder.ClientUpdatedAt.Time)
	}
	return &syncnestv1.UserFolder{
		Id:              strconv.FormatInt(summary.Folder.ID, 10),
		Name:            summary.Folder.Name,
		FileCount:       summary.FileCount,
		StorageBytes:    summary.StorageBytes,
		Revision:        summary.Folder.Revision,
		ClientUpdatedAt: clientUpdatedAt,
		UpdatedAt:       timestampOrNil(summary.UpdatedAt),
	}
}

func timestampOrNil(value time.Time) *timestamppb.Timestamp {
	if value.IsZero() {
		return nil
	}
	return timestamppb.New(value)
}
