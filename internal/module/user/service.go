//go:generate mockgen -source $GOFILE -destination ./service_mock.go -package $GOPACKAGE
package user

import (
	"context"
	"errors"

	"github.com/syncnest-io/syncnest-server/internal/module/user/model"
)

var (
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrInvalidSession     = errors.New("invalid session")
	ErrInvalidUser        = errors.New("invalid user")
	ErrUserExists         = errors.New("user already exists")
	ErrUserNotFound       = errors.New("user not found")
)

type Service interface {
	Create(ctx context.Context, params model.CreateUserParams) (model.User, error)
	Update(ctx context.Context, params model.UpdateUserParams) (model.User, error)
	List(ctx context.Context) ([]model.User, error)
	Login(ctx context.Context, username, password string) (model.User, model.TokenPair, error)
	LoginWithDevice(ctx context.Context, username, password string, device model.SessionDevice) (model.User, model.TokenPair, error)
	Refresh(ctx context.Context, refreshToken string) (model.TokenPair, error)
	Current(ctx context.Context, accessToken string) (model.User, error)
	ChangePassword(ctx context.Context, accessToken, currentPassword, newPassword string) (model.User, model.TokenPair, error)
	ListSessions(ctx context.Context, accessToken string) ([]model.SessionInfo, error)
	RevokeSession(ctx context.Context, accessToken, sessionID string) error
	RevokeOtherSessions(ctx context.Context, accessToken string) (model.TokenPair, error)
	Logout(ctx context.Context, refreshToken string) error
	BeginDevicePairing(ctx context.Context, accessToken string, encryptionPublicKey, signingPublicKey []byte, deviceName string) (model.DevicePairing, error)
	GetDevicePairing(ctx context.Context, accessToken, pairingID string) (model.DevicePairingTarget, error)
	ApproveDevicePairing(ctx context.Context, accessToken, pairingID string, encryptedBundle, signature, encryptionPublicKey, signingPublicKey []byte) error
	CompleteDevicePairing(ctx context.Context, accessToken, pairingID string) (model.DevicePairingBundle, error)
	GetPolicy(ctx context.Context, userID int64) (model.UserPolicy, error)
	UpdatePolicy(ctx context.Context, params model.UserPolicyParams) (model.UserPolicy, error)
	GetDefaultPolicy(ctx context.Context) (model.UserPolicy, error)
	UpdateDefaultPolicy(ctx context.Context, params model.UserPolicyParams) (model.UserPolicy, error)
}
