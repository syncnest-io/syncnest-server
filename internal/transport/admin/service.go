package admin

import (
	"context"
	"time"

	"github.com/samber/do/v2"

	"github.com/syncnest-io/syncnest-server/internal/module/user"
	syncnestv1 "github.com/syncnest-io/syncnest-server/pkg/proto/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type Service struct {
	version   string
	startedAt time.Time
	users     user.Service
}

type Dependencies struct {
	Version   string
	StartedAt time.Time
}

func Init(i do.Injector) {
	do.Provide(i, New)
}

func New(i do.Injector) (syncnestv1.AdminServiceHandler, error) {
	dependencies, err := do.Invoke[Dependencies](i)
	if err != nil {
		return nil, err
	}
	users, err := do.Invoke[user.Service](i)
	if err != nil {
		return nil, err
	}
	return NewWithDependencies(dependencies.Version, dependencies.StartedAt, users), nil
}

func NewWithDependencies(version string, startedAt time.Time, users user.Service) *Service {
	return &Service{version: version, startedAt: startedAt, users: users}
}

func (s *Service) GetSystemInfo(context.Context, *syncnestv1.GetSystemInfoRequest) (*syncnestv1.GetSystemInfoResponse, error) {
	return &syncnestv1.GetSystemInfoResponse{
		ServiceName: "syncnest-admin",
		Version:     s.version,
		StartedAt:   timestamppb.New(s.startedAt),
	}, nil
}
