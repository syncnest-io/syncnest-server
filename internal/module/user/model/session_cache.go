package model

type SessionCache struct {
	Username       string `json:"username"`
	RefreshTokenID string `json:"refresh_token_id"`
	SessionVersion uint64 `json:"session_version"`
}
