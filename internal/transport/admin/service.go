package admin

import (
	"context"
	"time"

	syncnestv1 "github.com/syncnest-io/syncnest-server/pkg/proto/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type Service struct {
	version   string
	startedAt time.Time
}

func New(version string, startedAt time.Time) *Service {
	return &Service{version: version, startedAt: startedAt}
}

func (s *Service) GetSystemInfo(context.Context, *syncnestv1.GetSystemInfoRequest) (*syncnestv1.GetSystemInfoResponse, error) {
	return &syncnestv1.GetSystemInfoResponse{
		ServiceName: "syncnest-admin",
		Version:     s.version,
		StartedAt:   timestamppb.New(s.startedAt),
	}, nil
}
