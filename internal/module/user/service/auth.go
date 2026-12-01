package service

import (
	"context"
	"errors"
	"fmt"

	"golang.org/x/crypto/bcrypt"

	"github.com/syncnest-io/syncnest-server/internal/module/user"
	"github.com/syncnest-io/syncnest-server/internal/module/user/model"
)

func (s *Service) Login(ctx context.Context, username, password string) (model.User, model.TokenPair, error) {
	if err := ctx.Err(); err != nil {
		return model.User{}, model.TokenPair{}, err
	}

	stored, err := s.findUser(ctx, username)
	if err != nil {
		if errors.Is(err, user.ErrInvalidCredentials) {
			return model.User{}, model.TokenPair{}, user.ErrInvalidCredentials
		}
		return model.User{}, model.TokenPair{}, err
	}
	if bcrypt.CompareHashAndPassword(stored.PasswordHash, []byte(password)) != nil {
		return model.User{}, model.TokenPair{}, user.ErrInvalidCredentials
	}

	sessionID, err := newTokenID()
	if err != nil {
		return model.User{}, model.TokenPair{}, err
	}
	tokens, refreshTokenID, err := s.issueTokenPair(stored.Username, sessionID)
	if err != nil {
		return model.User{}, model.TokenPair{}, err
	}
	state := model.SessionCache{Username: stored.Username, RefreshTokenID: refreshTokenID}
	if err := s.sessions.Create(ctx, sessionID, state, refreshTokenTTL); err != nil {
		return model.User{}, model.TokenPair{}, fmt.Errorf("store session: %w", err)
	}
	return *stored, tokens, nil
}

func (s *Service) Refresh(ctx context.Context, refreshToken string) (model.TokenPair, error) {
	if err := ctx.Err(); err != nil {
		return model.TokenPair{}, err
	}
	claims, err := s.parseToken(refreshToken, refreshTokenType)
	if err != nil {
		return model.TokenPair{}, user.ErrInvalidSession
	}
	state, err := s.loadSession(ctx, claims)
	if err != nil {
		return model.TokenPair{}, err
	}
	if state.RefreshTokenID != claims.ID {
		return model.TokenPair{}, user.ErrInvalidSession
	}
	tokens, refreshTokenID, err := s.issueTokenPair(claims.Subject, claims.SessionID)
	if err != nil {
		return model.TokenPair{}, err
	}
	nextState := model.SessionCache{Username: state.Username, RefreshTokenID: refreshTokenID}
	rotated, err := s.sessions.Rotate(ctx, claims.SessionID, state, nextState, refreshTokenTTL)
	if err != nil {
		return model.TokenPair{}, fmt.Errorf("rotate session: %w", err)
	}
	if !rotated {
		return model.TokenPair{}, user.ErrInvalidSession
	}
	return tokens, nil
}

func (s *Service) Current(ctx context.Context, accessToken string) (model.User, error) {
	if err := ctx.Err(); err != nil {
		return model.User{}, err
	}
	claims, err := s.parseToken(accessToken, accessTokenType)
	if err != nil {
		return model.User{}, user.ErrInvalidSession
	}
	return s.loadSessionUser(ctx, claims)
}

func (s *Service) loadSessionUser(ctx context.Context, claims *tokenClaims) (model.User, error) {
	state, err := s.loadSession(ctx, claims)
	if err != nil {
		return model.User{}, err
	}
	stored, err := s.findUser(ctx, state.Username)
	if errors.Is(err, user.ErrInvalidCredentials) {
		_ = s.sessions.Delete(ctx, claims.SessionID)
		return model.User{}, user.ErrInvalidSession
	}
	if err != nil {
		return model.User{}, err
	}
	return *stored, nil
}

func (s *Service) loadSession(ctx context.Context, claims *tokenClaims) (model.SessionCache, error) {
	state, err := s.sessions.Get(ctx, claims.SessionID)
	if err != nil {
		return model.SessionCache{}, err
	}
	if state.Username != claims.Subject {
		return model.SessionCache{}, user.ErrInvalidSession
	}
	return state, nil
}

func (s *Service) Logout(ctx context.Context, refreshToken string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	claims, err := s.parseToken(refreshToken, refreshTokenType)
	if err != nil {
		return user.ErrInvalidSession
	}
	state, err := s.loadSession(ctx, claims)
	if err != nil || state.RefreshTokenID != claims.ID {
		return user.ErrInvalidSession
	}
	revoked, err := s.sessions.Revoke(ctx, claims.SessionID, state)
	if err != nil {
		return fmt.Errorf("revoke session: %w", err)
	}
	if !revoked {
		return user.ErrInvalidSession
	}
	return nil
}
