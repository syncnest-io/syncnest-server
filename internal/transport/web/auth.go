package web

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/syncnest-io/syncnest-server/internal/module/user"
)

const sessionCookieName = "syncnest_session"

type AuthHandler struct {
	users user.Service
	mux   *http.ServeMux
}

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type userResponse struct {
	User user.User `json:"user"`
}

type errorResponse struct {
	Error string `json:"error"`
}

func NewAuthHandler(users user.Service) *AuthHandler {
	handler := &AuthHandler{users: users, mux: http.NewServeMux()}
	handler.mux.HandleFunc("POST /api/auth/login", handler.login)
	handler.mux.HandleFunc("GET /api/auth/me", handler.currentUser)
	handler.mux.HandleFunc("POST /api/auth/logout", handler.logout)
	return handler
}

func (h *AuthHandler) ServeHTTP(response http.ResponseWriter, request *http.Request) {
	h.mux.ServeHTTP(response, request)
}

func (h *AuthHandler) login(response http.ResponseWriter, request *http.Request) {
	var input loginRequest
	if err := decodeJSON(request, &input); err != nil {
		writeJSON(response, http.StatusBadRequest, errorResponse{Error: "invalid request"})
		return
	}

	currentUser, session, err := h.users.Login(request.Context(), input.Username, input.Password)
	if errors.Is(err, user.ErrInvalidCredentials) {
		writeJSON(response, http.StatusUnauthorized, errorResponse{Error: "invalid credentials"})
		return
	}
	if err != nil {
		writeJSON(response, http.StatusInternalServerError, errorResponse{Error: "login failed"})
		return
	}

	http.SetCookie(response, &http.Cookie{
		Name:     sessionCookieName,
		Value:    session.Token,
		Path:     "/",
		Expires:  session.ExpiresAt,
		MaxAge:   maxAge(session.ExpiresAt),
		HttpOnly: true,
		Secure:   request.TLS != nil,
		SameSite: http.SameSiteLaxMode,
	})
	writeJSON(response, http.StatusOK, userResponse{User: currentUser})
}

func (h *AuthHandler) currentUser(response http.ResponseWriter, request *http.Request) {
	cookie, err := request.Cookie(sessionCookieName)
	if err != nil {
		writeJSON(response, http.StatusUnauthorized, errorResponse{Error: "authentication required"})
		return
	}

	currentUser, err := h.users.Current(request.Context(), cookie.Value)
	if errors.Is(err, user.ErrInvalidSession) {
		clearSessionCookie(response, request)
		writeJSON(response, http.StatusUnauthorized, errorResponse{Error: "authentication required"})
		return
	}
	if err != nil {
		writeJSON(response, http.StatusInternalServerError, errorResponse{Error: "user lookup failed"})
		return
	}
	writeJSON(response, http.StatusOK, userResponse{User: currentUser})
}

func (h *AuthHandler) logout(response http.ResponseWriter, request *http.Request) {
	if cookie, err := request.Cookie(sessionCookieName); err == nil {
		if err := h.users.Logout(request.Context(), cookie.Value); err != nil {
			writeJSON(response, http.StatusInternalServerError, errorResponse{Error: "logout failed"})
			return
		}
	}
	clearSessionCookie(response, request)
	response.WriteHeader(http.StatusNoContent)
}

func decodeJSON(request *http.Request, target any) error {
	defer request.Body.Close()
	decoder := json.NewDecoder(io.LimitReader(request.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("request body must contain one JSON value")
	}
	return nil
}

func writeJSON(response http.ResponseWriter, status int, body any) {
	response.Header().Set("Content-Type", "application/json; charset=utf-8")
	response.WriteHeader(status)
	_ = json.NewEncoder(response).Encode(body)
}

func clearSessionCookie(response http.ResponseWriter, request *http.Request) {
	http.SetCookie(response, &http.Cookie{
		Name:     sessionCookieName,
		Path:     "/",
		MaxAge:   -1,
		Expires:  time.Unix(1, 0),
		HttpOnly: true,
		Secure:   request.TLS != nil,
		SameSite: http.SameSiteLaxMode,
	})
}

func maxAge(expiresAt time.Time) int {
	seconds := int(time.Until(expiresAt).Seconds())
	if seconds < 1 {
		return 1
	}
	return seconds
}
