package service

import (
	"crypto/rand"
	"encoding/base64"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/syncnest-io/syncnest-server/internal/module/user"
	"github.com/syncnest-io/syncnest-server/internal/module/user/model"
)

const (
	jwtIssuer        = "syncnest"
	jwtAudience      = "syncnest-admin"
	accessTokenType  = "access"
	refreshTokenType = "refresh"
	accessTokenTTL   = 15 * time.Minute
	refreshTokenTTL  = 7 * 24 * time.Hour
)

type tokenClaims struct {
	TokenType string `json:"token_type"`
	SessionID string `json:"sid"`
	jwt.RegisteredClaims
}

func (s *Service) issueTokenPair(username, sessionID string) (model.TokenPair, string, error) {
	access, err := s.issueAccessToken(username, sessionID)
	if err != nil {
		return model.TokenPair{}, "", err
	}
	now := s.currentTime()
	refreshExpiresAt := now.Add(refreshTokenTTL)
	refreshTokenID, err := newTokenID()
	if err != nil {
		return model.TokenPair{}, "", err
	}
	refresh, err := s.signToken(username, sessionID, refreshTokenType, refreshTokenID, now, refreshExpiresAt)
	if err != nil {
		return model.TokenPair{}, "", err
	}
	return model.TokenPair{
		AccessToken:           access.Token,
		RefreshToken:          refresh,
		AccessTokenExpiresAt:  access.ExpiresAt,
		RefreshTokenExpiresAt: refreshExpiresAt,
	}, refreshTokenID, nil
}

func (s *Service) issueAccessToken(username, sessionID string) (model.AccessToken, error) {
	now := s.currentTime()
	expiresAt := now.Add(accessTokenTTL)
	tokenID, err := newTokenID()
	if err != nil {
		return model.AccessToken{}, err
	}
	token, err := s.signToken(username, sessionID, accessTokenType, tokenID, now, expiresAt)
	return model.AccessToken{Token: token, ExpiresAt: expiresAt}, err
}

func (s *Service) signToken(username, sessionID, tokenType, tokenID string, issuedAt, expiresAt time.Time) (string, error) {
	claims := tokenClaims{
		TokenType: tokenType,
		SessionID: sessionID,
		Issuer:    jwtIssuer,
		Subject:   username,
		Audience:  jwt.ClaimStrings{jwtAudience},
		ExpiresAt: jwt.NewNumericDate(expiresAt),
		IssuedAt:  jwt.NewNumericDate(issuedAt),
		NotBefore: jwt.NewNumericDate(issuedAt),
		ID:        tokenID,
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(s.jwtSecret)
}

func (s *Service) parseToken(rawToken, expectedType string) (*tokenClaims, error) {
	if rawToken == "" {
		return nil, user.ErrInvalidSession
	}
	claims := &tokenClaims{}
	token, err := jwt.ParseWithClaims(rawToken, claims, func(*jwt.Token) (any, error) {
		return s.jwtSecret, nil
	},
		jwt.WithAudience(jwtAudience),
		jwt.WithExpirationRequired(),
		jwt.WithIssuedAt(),
		jwt.WithIssuer(jwtIssuer),
		jwt.WithTimeFunc(s.currentTime),
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
	)
	if err != nil || !token.Valid || claims.TokenType != expectedType || claims.SessionID == "" || claims.Subject == "" {
		return nil, user.ErrInvalidSession
	}
	return claims, nil
}

func newTokenID() (string, error) {
	random := make([]byte, 32)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(random), nil
}
