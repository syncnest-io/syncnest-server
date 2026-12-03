package admin

import (
	"context"

	"github.com/samber/do/v2"

	"github.com/syncnest-io/syncnest-server/internal/module/drive"
	"github.com/syncnest-io/syncnest-server/internal/module/user"
	"github.com/syncnest-io/syncnest-server/internal/server"
	adminv1 "github.com/syncnest-io/syncnest-server/pkg/proto/syncnest/web/v1/admin"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type Service struct {
	profile server.Profile
	drives  drive.Service
	users   user.Service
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
	return &Service{profile: profile, drives: drives, users: users}, nil
}

func (s *Service) GetSystemInfo(context.Context, *adminv1.GetSystemInfoRequest) (*adminv1.GetSystemInfoResponse, error) {
	return &adminv1.GetSystemInfoResponse{
		ServiceName: "syncnest-admin",
		Version:     s.profile.Version,
		StartedAt:   timestamppb.New(s.profile.StartedAt),
	}, nil
}
