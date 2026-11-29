package desktop

import (
	"context"
	"time"

	"github.com/samber/do/v2"

	syncnestv1 "github.com/syncnest-io/syncnest-server/pkg/proto/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type Service struct {
	version string
	now     func() time.Time
}

type Dependencies struct {
	Version string
}

func Init(i do.Injector) {
	do.Provide(i, New)
}

func New(i do.Injector) (syncnestv1.DesktopServiceHandler, error) {
	dependencies, err := do.Invoke[Dependencies](i)
	if err != nil {
		return nil, err
	}
	return NewWithDependencies(dependencies.Version), nil
}

func NewWithDependencies(version string) *Service {
	return &Service{version: version, now: time.Now}
}

func (s *Service) Ping(context.Context, *syncnestv1.PingRequest) (*syncnestv1.PingResponse, error) {
	return &syncnestv1.PingResponse{
		ServiceName:   "syncnest-desktop",
		ServerVersion: s.version,
		ServerTime:    timestamppb.New(s.now()),
	}, nil
}
