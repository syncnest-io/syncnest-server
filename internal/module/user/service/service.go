package service

import (
	"errors"
	"time"

	"github.com/samber/do/v2"

	"github.com/syncnest-io/syncnest-server/internal/config"
	"github.com/syncnest-io/syncnest-server/internal/module/user"
	userdao "github.com/syncnest-io/syncnest-server/internal/module/user/dao"
)

type Service struct {
	sessions    user.SessionCacheDAO
	sessionDAO  user.SessionDAO
	users       user.UserDAO
	policies    user.UserPolicyDAO
	jwtSecret   []byte
	currentTime func() time.Time
}

var _ user.Service = (*Service)(nil)

func Init(i do.Injector) {
	userdao.Init(i)
	do.Provide(i, New)
}

func New(i do.Injector) (user.Service, error) {
	cfg, err := do.Invoke[config.Config](i)
	if err != nil {
		return nil, err
	}
	sessions, err := do.Invoke[user.SessionCacheDAO](i)
	if err != nil {
		return nil, err
	}
	users, err := do.Invoke[user.UserDAO](i)
	if err != nil {
		return nil, err
	}
	policies, err := do.Invoke[user.UserPolicyDAO](i)
	if err != nil {
		return nil, err
	}
	sessionDAO, err := do.Invoke[user.SessionDAO](i)
	if err != nil {
		return nil, err
	}
	service, err := NewWithDependenciesAndSessionDAO(users, sessions, sessionDAO, cfg.Auth.JWTSecret)
	if err != nil {
		return nil, err
	}
	service.policies = policies
	return service, nil
}

func NewWithDependencies(users user.UserDAO, sessions user.SessionCacheDAO, jwtSecret string) (*Service, error) {
	return NewWithDependenciesAndSessionDAO(users, sessions, nil, jwtSecret)
}

func NewWithDependenciesAndSessionDAO(users user.UserDAO, sessions user.SessionCacheDAO, sessionDAO user.SessionDAO, jwtSecret string) (*Service, error) {
	service, err := NewWithUserDAO(users)
	if err != nil {
		return nil, err
	}
	if sessions == nil {
		return nil, errors.New("session cache DAO is required")
	}
	if len(jwtSecret) < 32 {
		return nil, errors.New("a JWT secret of at least 32 bytes is required")
	}
	service.sessions = sessions
	service.sessionDAO = sessionDAO
	service.jwtSecret = []byte(jwtSecret)
	return service, nil
}

func NewWithUserDAO(users user.UserDAO) (*Service, error) {
	if users == nil {
		return nil, errors.New("user DAO is required")
	}
	return &Service{
		users:       users,
		currentTime: time.Now,
	}, nil
}
