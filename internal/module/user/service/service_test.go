package service

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/syncnest-io/syncnest-server/internal/module/user"
)

func TestMemoryServiceLoginLifecycle(t *testing.T) {
	service, err := NewMemoryService(SeedUser{
		ID:          1,
		Username:    "Admin",
		DisplayName: "Administrator",
		Role:        "admin",
	}, "secret", time.Hour)
	if err != nil {
		t.Fatal(err)
	}

	loggedInUser, session, err := service.Login(context.Background(), " admin ", "secret")
	if err != nil {
		t.Fatalf("Login() error = %v", err)
	}
	if loggedInUser.Username != "admin" || session.Token == "" {
		t.Fatalf("Login() = %#v, %#v", loggedInUser, session)
	}

	currentUser, err := service.Current(context.Background(), session.Token)
	if err != nil || !reflect.DeepEqual(currentUser, loggedInUser) {
		t.Fatalf("Current() = %#v, %v", currentUser, err)
	}
	if err := service.Logout(context.Background(), session.Token); err != nil {
		t.Fatalf("Logout() error = %v", err)
	}
	if _, err := service.Current(context.Background(), session.Token); !errors.Is(err, user.ErrInvalidSession) {
		t.Fatalf("Current() error = %v, want ErrInvalidSession", err)
	}
}

func TestMemoryServiceRejectsInvalidPassword(t *testing.T) {
	service, err := NewMemoryService(SeedUser{ID: 1, Username: "admin"}, "secret", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := service.Login(context.Background(), "admin", "wrong"); !errors.Is(err, user.ErrInvalidCredentials) {
		t.Fatalf("Login() error = %v, want ErrInvalidCredentials", err)
	}
}
