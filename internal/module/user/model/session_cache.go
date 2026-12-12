package model

type SessionCache struct {
	Username       string `json:"username"`
	RefreshTokenID string `json:"refresh_token_id"`
	SessionVersion uint64 `json:"session_version"`
	DeviceName     string `json:"device_name,omitempty"`
	Platform       string `json:"platform,omitempty"`
	AppVersion     string `json:"app_version,omitempty"`
}
