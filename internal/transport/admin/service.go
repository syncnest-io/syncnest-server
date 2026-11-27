package admin

import (
	"context"
	"time"

	"github.com/syncnest-io/syncnest-server/internal/module/user"
	syncnestv1 "github.com/syncnest-io/syncnest-server/pkg/proto/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type Service struct {
	version   string
	startedAt time.Time
	users     user.Service
}

func New(version string, startedAt time.Time, users user.Service) *Service {
	return &Service{version: version, startedAt: startedAt, users: users}
}

func (s *Service) GetSystemInfo(context.Context, *syncnestv1.GetSystemInfoRequest) (*syncnestv1.GetSystemInfoResponse, error) {
	return &syncnestv1.GetSystemInfoResponse{
		ServiceName: "syncnest-admin",
		Version:     s.version,
		StartedAt:   timestamppb.New(s.startedAt),
	}, nil
}
