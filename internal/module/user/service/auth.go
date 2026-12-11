package service

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/syncnest-io/syncnest-server/internal/module/user"
	"github.com/syncnest-io/syncnest-server/internal/module/user/model"
	"github.com/syncnest-io/syncnest-server/pkg/db"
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
	if effectiveStatus(stored.Status) != model.StatusEnabled {
		return model.User{}, model.TokenPair{}, user.ErrInvalidCredentials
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
	state := model.SessionCache{
		Username:       stored.Username,
		RefreshTokenID: refreshTokenID,
		SessionVersion: effectiveSessionVersion(stored.SessionVersion),
	}
	if err := s.sessions.Create(ctx, sessionID, state, refreshTokenTTL); err != nil {
		return model.User{}, model.TokenPair{}, fmt.Errorf("store session: %w", err)
	}
	if err := s.persistSession(ctx, stored.ID, sessionID, refreshTokenID, s.currentTime()); err != nil {
		_ = s.sessions.Delete(ctx, sessionID)
		return model.User{}, model.TokenPair{}, fmt.Errorf("persist session: %w", err)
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
	if _, err := s.validateSessionUser(ctx, state); err != nil {
		_ = s.sessions.Delete(ctx, claims.SessionID)
		return model.TokenPair{}, user.ErrInvalidSession
	}
	tokens, refreshTokenID, err := s.issueTokenPair(claims.Subject, claims.SessionID)
	if err != nil {
		return model.TokenPair{}, err
	}
	nextState := model.SessionCache{
		Username:       state.Username,
		RefreshTokenID: refreshTokenID,
		SessionVersion: state.SessionVersion,
	}
	rotated, err := s.sessions.Rotate(ctx, claims.SessionID, state, nextState, refreshTokenTTL)
	if err != nil {
		return model.TokenPair{}, fmt.Errorf("rotate session: %w", err)
	}
	if !rotated {
		return model.TokenPair{}, user.ErrInvalidSession
	}
	if s.sessionDAO != nil {
		_, _ = s.sessionDAO.Update(ctx, &model.SessionFilter{SessionID: db.Eq(claims.SessionID)}, map[string]any{
			"token_hash":   hashSessionValue(refreshTokenID),
			"last_seen_at": s.currentTime(),
			"expires_at":   s.currentTime().Add(refreshTokenTTL),
		})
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

func (s *Service) ChangePassword(ctx context.Context, accessToken, currentPassword, newPassword string) (model.User, model.TokenPair, error) {
	if err := ctx.Err(); err != nil {
		return model.User{}, model.TokenPair{}, err
	}
	if currentPassword == "" || len(newPassword) < 8 || currentPassword == newPassword {
		return model.User{}, model.TokenPair{}, user.ErrInvalidUser
	}

	claims, err := s.parseToken(accessToken, accessTokenType)
	if err != nil {
		return model.User{}, model.TokenPair{}, user.ErrInvalidSession
	}
	stored, err := s.loadSessionUser(ctx, claims)
	if err != nil {
		return model.User{}, model.TokenPair{}, err
	}
	if bcrypt.CompareHashAndPassword(stored.PasswordHash, []byte(currentPassword)) != nil {
		return model.User{}, model.TokenPair{}, user.ErrInvalidCredentials
	}

	passwordHash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return model.User{}, model.TokenPair{}, fmt.Errorf("hash password: %w", err)
	}
	nextSessionVersion := effectiveSessionVersion(stored.SessionVersion) + 1
	sessionID, err := newTokenID()
	if err != nil {
		return model.User{}, model.TokenPair{}, err
	}
	tokens, refreshTokenID, err := s.issueTokenPair(stored.Username, sessionID)
	if err != nil {
		return model.User{}, model.TokenPair{}, err
	}
	nextSession := model.SessionCache{
		Username:       stored.Username,
		RefreshTokenID: refreshTokenID,
		SessionVersion: nextSessionVersion,
	}
	if err := s.sessions.Create(ctx, sessionID, nextSession, refreshTokenTTL); err != nil {
		return model.User{}, model.TokenPair{}, fmt.Errorf("store replacement session: %w", err)
	}
	if err := s.users.UpdateOne(ctx, &stored, map[string]any{
		"password_hash":   passwordHash,
		"session_version": nextSessionVersion,
	}); err != nil {
		_ = s.sessions.Delete(ctx, sessionID)
		return model.User{}, model.TokenPair{}, fmt.Errorf("change password: %w", err)
	}
	stored.PasswordHash = passwordHash
	stored.SessionVersion = nextSessionVersion
	s.revokePersistedSessions(ctx, stored.ID, s.currentTime())
	if err := s.persistSession(ctx, stored.ID, sessionID, refreshTokenID, s.currentTime()); err != nil {
		_ = s.sessions.Delete(ctx, sessionID)
		return model.User{}, model.TokenPair{}, fmt.Errorf("persist replacement session: %w", err)
	}
	return stored, tokens, nil
}

func (s *Service) ListSessions(ctx context.Context, accessToken string) ([]model.SessionInfo, error) {
	claims, err := s.parseToken(accessToken, accessTokenType)
	if err != nil {
		return nil, user.ErrInvalidSession
	}
	stored, err := s.loadSessionUser(ctx, claims)
	if err != nil {
		return nil, err
	}
	if s.sessionDAO == nil {
		return []model.SessionInfo{{ID: claims.SessionID, Label: "当前浏览器", CreatedAt: s.currentTime(), ExpiresAt: s.currentTime().Add(refreshTokenTTL), LastSeenAt: s.currentTime(), Current: true}}, nil
	}
	rows, err := s.sessionDAO.Find(ctx, &model.SessionFilter{UserID: db.Eq(stored.ID)}, db.WithWhere("revoked_at IS NULL AND expires_at > ?", s.currentTime()), db.WithOrder("-created_at", []string{"created_at"}))
	if err != nil {
		return nil, fmt.Errorf("list sessions: %w", err)
	}
	items := make([]model.SessionInfo, 0, len(rows))
	for _, row := range rows {
		if row == nil {
			continue
		}
		items = append(items, model.SessionInfo{
			ID: strconv.FormatInt(row.ID, 10), Label: "管理后台浏览器", CreatedAt: row.CreatedAt,
			ExpiresAt: row.ExpiresAt, LastSeenAt: row.LastSeenAt, Current: row.SessionID == claims.SessionID,
		})
	}
	if !slices.ContainsFunc(items, func(item model.SessionInfo) bool { return item.Current }) {
		items = append(items, model.SessionInfo{ID: claims.SessionID, Label: "当前浏览器", CreatedAt: s.currentTime(), ExpiresAt: s.currentTime().Add(refreshTokenTTL), LastSeenAt: s.currentTime(), Current: true})
	}
	return items, nil
}

func (s *Service) RevokeSession(ctx context.Context, accessToken, sessionID string) error {
	claims, err := s.parseToken(accessToken, accessTokenType)
	if err != nil {
		return user.ErrInvalidSession
	}
	stored, err := s.loadSessionUser(ctx, claims)
	if err != nil {
		return err
	}
	if s.sessionDAO == nil {
		if sessionID != claims.SessionID {
			return user.ErrInvalidSession
		}
		return s.revokeCacheSession(ctx, claims.SessionID)
	}
	id, err := strconv.ParseInt(sessionID, 10, 64)
	if err != nil || id <= 0 {
		return user.ErrInvalidSession
	}
	row, err := s.sessionDAO.FindOne(ctx, &model.SessionFilter{ID: db.Eq(id), UserID: db.Eq(stored.ID)})
	if db.IsRecordNotFound(err) || row == nil {
		return user.ErrInvalidSession
	}
	if err != nil {
		return fmt.Errorf("find session: %w", err)
	}
	if row.RevokedAt.Valid || !row.ExpiresAt.After(s.currentTime()) {
		return user.ErrInvalidSession
	}
	if row.SessionID == claims.SessionID {
		if err := s.revokeCacheSession(ctx, row.SessionID); err != nil {
			return err
		}
	} else {
		_ = s.sessions.Delete(ctx, row.SessionID)
	}
	if _, err := s.sessionDAO.Update(ctx, &model.SessionFilter{ID: db.Eq(id)}, map[string]any{"revoked_at": sql.NullTime{Time: s.currentTime(), Valid: true}}); err != nil {
		return fmt.Errorf("revoke session record: %w", err)
	}
	return nil
}

func (s *Service) RevokeOtherSessions(ctx context.Context, accessToken string) (model.TokenPair, error) {
	claims, err := s.parseToken(accessToken, accessTokenType)
	if err != nil {
		return model.TokenPair{}, user.ErrInvalidSession
	}
	stored, err := s.loadSessionUser(ctx, claims)
	if err != nil {
		return model.TokenPair{}, err
	}
	nextVersion := effectiveSessionVersion(stored.SessionVersion) + 1
	newSessionID, err := newTokenID()
	if err != nil {
		return model.TokenPair{}, err
	}
	tokens, refreshTokenID, err := s.issueTokenPair(stored.Username, newSessionID)
	if err != nil {
		return model.TokenPair{}, err
	}
	state := model.SessionCache{Username: stored.Username, RefreshTokenID: refreshTokenID, SessionVersion: nextVersion}
	if err := s.sessions.Create(ctx, newSessionID, state, refreshTokenTTL); err != nil {
		return model.TokenPair{}, fmt.Errorf("store replacement session: %w", err)
	}
	if err := s.users.UpdateOne(ctx, &stored, map[string]any{"session_version": nextVersion}); err != nil {
		_ = s.sessions.Delete(ctx, newSessionID)
		return model.TokenPair{}, fmt.Errorf("revoke other sessions: %w", err)
	}
	s.revokePersistedSessions(ctx, stored.ID, s.currentTime())
	if err := s.persistSession(ctx, stored.ID, newSessionID, refreshTokenID, s.currentTime()); err != nil {
		_ = s.sessions.Delete(ctx, newSessionID)
		return model.TokenPair{}, fmt.Errorf("persist replacement session: %w", err)
	}
	return tokens, nil
}

func (s *Service) loadSessionUser(ctx context.Context, claims *tokenClaims) (model.User, error) {
	state, err := s.loadSession(ctx, claims)
	if err != nil {
		return model.User{}, err
	}
	stored, err := s.validateSessionUser(ctx, state)
	if errors.Is(err, user.ErrInvalidCredentials) {
		_ = s.sessions.Delete(ctx, claims.SessionID)
		return model.User{}, user.ErrInvalidSession
	}
	if err != nil {
		return model.User{}, err
	}
	return *stored, nil
}

func (s *Service) validateSessionUser(ctx context.Context, state model.SessionCache) (*model.User, error) {
	stored, err := s.findUser(ctx, state.Username)
	if err != nil {
		return nil, err
	}
	if effectiveStatus(stored.Status) != model.StatusEnabled ||
		state.SessionVersion != effectiveSessionVersion(stored.SessionVersion) {
		return nil, user.ErrInvalidCredentials
	}
	return stored, nil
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
	if s.sessionDAO != nil {
		_, _ = s.sessionDAO.Update(ctx, &model.SessionFilter{SessionID: db.Eq(claims.SessionID)}, map[string]any{"revoked_at": sql.NullTime{Time: s.currentTime(), Valid: true}})
	}
	return nil
}

func (s *Service) persistSession(ctx context.Context, userID int64, sessionID, refreshTokenID string, now time.Time) error {
	if s.sessionDAO == nil {
		return nil
	}
	return s.sessionDAO.Create(ctx, &model.Session{
		UserID: userID, SessionID: sessionID, TokenHash: hashSessionValue(refreshTokenID),
		ExpiresAt: now.Add(refreshTokenTTL), LastSeenAt: now,
	})
}

func (s *Service) revokePersistedSessions(ctx context.Context, userID int64, now time.Time) {
	if s.sessionDAO == nil {
		return
	}
	_, _ = s.sessionDAO.Update(ctx, &model.SessionFilter{UserID: db.Eq(userID)}, map[string]any{"revoked_at": sql.NullTime{Time: now, Valid: true}})
}

func (s *Service) revokeCacheSession(ctx context.Context, sessionID string) error {
	state, err := s.sessions.Get(ctx, sessionID)
	if err != nil {
		return user.ErrInvalidSession
	}
	revoked, err := s.sessions.Revoke(ctx, sessionID, state)
	if err != nil {
		return fmt.Errorf("revoke session: %w", err)
	}
	if !revoked {
		return user.ErrInvalidSession
	}
	return nil
}

func hashSessionValue(value string) string {
	hash := sha256.Sum256([]byte(value))
	return hex.EncodeToString(hash[:])
}
