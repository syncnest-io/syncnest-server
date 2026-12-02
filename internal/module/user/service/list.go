package service

import (
	"context"
	"fmt"

	"github.com/syncnest-io/syncnest-server/internal/module/user/model"
	"github.com/syncnest-io/syncnest-server/pkg/db"
)

func (s *Service) List(ctx context.Context) ([]model.User, error) {
	stored, err := s.users.Find(ctx, nil, db.WithOrder("display_name,username", []string{"display_name", "username"}))
	if err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}
	users := make([]model.User, 0, len(stored))
	for _, item := range stored {
		if item != nil {
			users = append(users, *item)
		}
	}
	return users, nil
}
