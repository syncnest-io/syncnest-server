package web

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/syncnest-io/syncnest-server/internal/module/user"
)

func TestAuthHandlerLoginCurrentAndLogout(t *testing.T) {
	handler := newTestAuthHandler(t)

	login := httptest.NewRequest(http.MethodPost, "/api/auth/login", bytes.NewBufferString(`{"username":"admin","password":"secret"}`))
	loginResponse := httptest.NewRecorder()
	handler.ServeHTTP(loginResponse, login)
	if loginResponse.Code != http.StatusOK {
		t.Fatalf("login status = %d; body = %s", loginResponse.Code, loginResponse.Body.String())
	}
	cookies := loginResponse.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != sessionCookieName || !cookies[0].HttpOnly {
		t.Fatalf("login cookies = %#v", cookies)
	}

	me := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	me.AddCookie(cookies[0])
	meResponse := httptest.NewRecorder()
	handler.ServeHTTP(meResponse, me)
	if meResponse.Code != http.StatusOK {
		t.Fatalf("me status = %d; body = %s", meResponse.Code, meResponse.Body.String())
	}
	var body userResponse
	if err := json.NewDecoder(meResponse.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.User.Username != "admin" {
		t.Fatalf("me user = %#v", body.User)
	}

	logout := httptest.NewRequest(http.MethodPost, "/api/auth/logout", nil)
	logout.AddCookie(cookies[0])
	logoutResponse := httptest.NewRecorder()
	handler.ServeHTTP(logoutResponse, logout)
	if logoutResponse.Code != http.StatusNoContent {
		t.Fatalf("logout status = %d", logoutResponse.Code)
	}
}

func TestAuthHandlerRejectsInvalidCredentials(t *testing.T) {
	handler := newTestAuthHandler(t)
	request := httptest.NewRequest(http.MethodPost, "/api/auth/login", bytes.NewBufferString(`{"username":"admin","password":"wrong"}`))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d; body = %s", response.Code, response.Body.String())
	}
}

func newTestAuthHandler(t *testing.T) *AuthHandler {
	t.Helper()
	users, err := user.NewMemoryService(user.User{
		ID:          "1",
		Username:    "admin",
		DisplayName: "Administrator",
		Role:        "admin",
	}, "secret", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	return NewAuthHandler(users)
}
