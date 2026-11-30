package desktop

import (
	"context"
	"time"

	"github.com/samber/do/v2"

	"github.com/syncnest-io/syncnest-server/internal/server"
	syncnestv1 "github.com/syncnest-io/syncnest-server/pkg/proto/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type Service struct {
	profile server.Profile
}

func Init(i do.Injector, profile server.Profile) {
	do.Provide(i, func(do.Injector) (syncnestv1.DesktopServiceHandler, error) {
		return &Service{profile: profile}, nil
	})
}

func (s *Service) Ping(context.Context, *syncnestv1.PingRequest) (*syncnestv1.PingResponse, error) {
	return &syncnestv1.PingResponse{
		ServiceName:   "syncnest-desktop",
		ServerVersion: s.profile.Version,
		ServerTime:    timestamppb.New(time.Now()),
	}, nil
}
