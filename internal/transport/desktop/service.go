package desktop

import (
	"context"
	"time"

	syncnestv1 "github.com/syncnest-io/syncnest-server/pkg/proto/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type Service struct {
	version string
	now     func() time.Time
}

func New(version string) *Service {
	return &Service{version: version, now: time.Now}
}

func (s *Service) Ping(context.Context, *syncnestv1.PingRequest) (*syncnestv1.PingResponse, error) {
	return &syncnestv1.PingResponse{
		ServiceName:   "syncnest-desktop",
		ServerVersion: s.version,
		ServerTime:    timestamppb.New(s.now()),
	}, nil
}
