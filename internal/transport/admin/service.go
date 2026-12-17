package admin

import (
	"context"
	"log/slog"

	"github.com/samber/do/v2"

	"github.com/syncnest-io/syncnest-server/internal/module/drive"
	"github.com/syncnest-io/syncnest-server/internal/module/user"
	"github.com/syncnest-io/syncnest-server/internal/server"
	"github.com/syncnest-io/syncnest-server/pkg/cache"
	adminv1 "github.com/syncnest-io/syncnest-server/pkg/proto/syncnest/admin/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type Service struct {
	profile server.Profile
	drives  drive.Service
	users   user.Service
	login   *loginProtector
}

func Init(i do.Injector, profile server.Profile) {
	do.Provide(i, func(i do.Injector) (adminv1.AdminServiceHandler, error) {
		return New(i, profile)
	})
}

func New(i do.Injector, profile server.Profile) (adminv1.AdminServiceHandler, error) {
	drives, err := do.Invoke[drive.Service](i)
	if err != nil {
		return nil, err
	}
	users, err := do.Invoke[user.Service](i)
	if err != nil {
		return nil, err
	}
	cacheStore, err := do.Invoke[cache.Cache](i)
	if err != nil {
		// Production wiring supplies the shared Redis cache. The local fallback
		// keeps direct transport construction useful for embedded callers/tests.
		cacheStore = cache.NewMemory()
	}
	return &Service{profile: profile, drives: drives, users: users, login: newLoginProtector(cacheStore, slog.Default())}, nil
}

func (s *Service) GetSystemInfo(context.Context, *adminv1.GetSystemInfoRequest) (*adminv1.GetSystemInfoResponse, error) {
	return &adminv1.GetSystemInfoResponse{
		ServiceName: "syncnest-admin",
		Version:     s.profile.Version,
		StartedAt:   timestamppb.New(s.profile.StartedAt),
	}, nil
}
