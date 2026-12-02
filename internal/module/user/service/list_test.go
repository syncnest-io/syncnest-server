package service

import (
	"context"
	"testing"

	"github.com/golang/mock/gomock"

	"github.com/syncnest-io/syncnest-server/internal/module/user"
	"github.com/syncnest-io/syncnest-server/internal/module/user/model"
	"github.com/syncnest-io/syncnest-server/pkg/db"
)

func TestListUsersReturnsValueCopies(t *testing.T) {
	users := user.NewMockUserDAO(gomock.NewController(t))
	users.EXPECT().Find(gomock.Any(), nil, gomock.Any()).DoAndReturn(
		func(_ context.Context, _ *model.UserFilter, opts ...db.Option) ([]*model.User, error) {
			if len(opts) != 1 {
				t.Fatalf("Find() options = %d, want 1", len(opts))
			}
			return []*model.User{
				nil,
				{Model: db.Model{ID: 7}, Username: "linyu", DisplayName: "Lin Yu", Role: model.RoleUser},
			}, nil
		},
	)

	service, err := NewWithUserDAO(users)
	if err != nil {
		t.Fatal(err)
	}
	result, err := service.List(context.Background())
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(result) != 1 || result[0].ID != 7 || result[0].Username != "linyu" {
		t.Fatalf("List() = %#v", result)
	}
}
