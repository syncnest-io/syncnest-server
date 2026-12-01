package model

import "time"

type TokenPair struct {
	AccessToken           string
	RefreshToken          string
	AccessTokenExpiresAt  time.Time
	RefreshTokenExpiresAt time.Time
}

type AccessToken struct {
	Token     string
	ExpiresAt time.Time
}
