package admin

import (
	"context"
	"strconv"

	"connectrpc.com/connect/v2"
	"github.com/syncnest-io/syncnest-server/internal/module/drive/model"
	usermodel "github.com/syncnest-io/syncnest-server/internal/module/user/model"
	adminv1 "github.com/syncnest-io/syncnest-server/pkg/proto/syncnest/admin/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const (
	defaultTransferActivityLimit = 100
	maxTransferActivityLimit     = 200
)

func (s *Service) ListTransferActivities(ctx context.Context, request *adminv1.ListTransferActivitiesRequest) (*adminv1.ListTransferActivitiesResponse, error) {
	if err := s.requireAdmin(ctx); err != nil {
		return nil, err
	}

	limit := int(request.GetLimit())
	if limit == 0 {
		limit = defaultTransferActivityLimit
	} else if limit > maxTransferActivityLimit {
		limit = maxTransferActivityLimit
	}
	sessions, err := s.drives.ListUploadSessions(ctx, limit)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "transfer activity list failed")
	}
	users, err := s.users.List(ctx)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "user list failed")
	}
	usersByID := make(map[int64]usermodel.User, len(users))
	for _, stored := range users {
		usersByID[stored.ID] = stored
	}

	response := &adminv1.ListTransferActivitiesResponse{
		Activities: make([]*adminv1.TransferActivity, 0, len(sessions)),
	}
	for _, session := range sessions {
		response.Activities = append(response.Activities, transferActivityToProto(session, usersByID[session.OwnerID]))
	}
	return response, nil
}

func transferActivityToProto(session model.UploadSession, owner usermodel.User) *adminv1.TransferActivity {
	activity := &adminv1.TransferActivity{
		Id:               strconv.FormatInt(session.ID, 10),
		Direction:        "upload",
		OwnerId:          strconv.FormatInt(session.OwnerID, 10),
		OwnerUsername:    owner.Username,
		OwnerDisplayName: owner.DisplayName,
		FolderId:         strconv.FormatInt(session.FolderID, 10),
		FileName:         session.Name,
		MediaType:        session.MediaType,
		ExpectedBytes:    session.ExpectedSize,
		TransferredBytes: session.ReceivedSize,
		Status:           string(session.Status),
		CreatedAt:        timestampOrNil(session.CreatedAt),
		ExpiresAt:        timestampOrNil(session.ExpiresAt),
	}
	if session.CompletedAt.Valid {
		activity.CompletedAt = timestamppb.New(session.CompletedAt.Time)
	}
	return activity
}
