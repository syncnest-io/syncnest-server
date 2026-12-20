package service

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/syncnest-io/syncnest-server/internal/module/user"
	"github.com/syncnest-io/syncnest-server/internal/module/user/model"
	"github.com/syncnest-io/syncnest-server/pkg/db"
)

const devicePairingTTL = 10 * time.Minute

var (
	errPairingUnavailable = errors.New("device pairing is unavailable")
	errPairingExpired     = errors.New("device pairing has expired")
	errPairingInvalid     = errors.New("invalid device pairing")
)

func (s *Service) BeginDevicePairing(ctx context.Context, accessToken string, encryptionPublicKey, signingPublicKey []byte, deviceName string) (model.DevicePairing, error) {
	if s.sessionDAO == nil {
		return model.DevicePairing{}, errPairingUnavailable
	}
	claims, err := s.parseToken(accessToken, accessTokenType)
	if err != nil {
		return model.DevicePairing{}, user.ErrInvalidSession
	}
	_, stored, err := s.loadSessionStateUser(ctx, claims)
	if err != nil {
		return model.DevicePairing{}, err
	}
	if len(encryptionPublicKey) != 32 || len(signingPublicKey) != 32 {
		return model.DevicePairing{}, errPairingInvalid
	}
	now := s.currentTime()
	id, err := newTokenID()
	if err != nil {
		return model.DevicePairing{}, fmt.Errorf("create pairing id: %w", err)
	}
	expires := now.Add(devicePairingTTL)
	updated, err := s.sessionDAO.Update(ctx, &model.SessionFilter{
		SessionID: db.Eq(claims.SessionID), UserID: db.Eq(stored.ID),
	}, map[string]any{
		"device_encryption_public_key": append([]byte(nil), encryptionPublicKey...),
		"device_signing_public_key":    append([]byte(nil), signingPublicKey...),
		"device_name":                  normalizeSessionDevice(model.SessionDevice{Name: deviceName}).Name,
		"pairing_id":                   id,
		"pairing_expires_at":           sql.NullTime{Time: expires, Valid: true},
		"pairing_source_session_id":    "",
		"pairing_bundle":               nil,
		"pairing_signature":            nil,
	})
	if err != nil {
		return model.DevicePairing{}, fmt.Errorf("store device pairing: %w", err)
	}
	if updated == 0 {
		return model.DevicePairing{}, user.ErrInvalidSession
	}
	return model.DevicePairing{ID: id, ExpiresAt: expires}, nil
}

func (s *Service) GetDevicePairing(ctx context.Context, accessToken, pairingID string) (model.DevicePairingTarget, error) {
	source, ownerID, err := s.currentPersistedSession(ctx, accessToken)
	if err != nil {
		return model.DevicePairingTarget{}, err
	}
	target, err := s.findPairingTarget(ctx, ownerID, pairingID)
	if err != nil {
		return model.DevicePairingTarget{}, err
	}
	if target.SessionID == source.SessionID || target.PairingSourceSessionID != "" {
		return model.DevicePairingTarget{}, errPairingInvalid
	}
	return model.DevicePairingTarget{
		ID: target.SessionID, DeviceName: target.DeviceName,
		EncryptionPublicKey: append([]byte(nil), target.DeviceEncryptionPublicKey...),
		SigningPublicKey:    append([]byte(nil), target.DeviceSigningPublicKey...),
		ExpiresAt:           target.PairingExpiresAt.Time,
	}, nil
}

func (s *Service) ApproveDevicePairing(ctx context.Context, accessToken, pairingID string, encryptedBundle, signature, encryptionPublicKey, signingPublicKey []byte) error {
	source, ownerID, err := s.currentPersistedSession(ctx, accessToken)
	if err != nil {
		return err
	}
	if len(encryptedBundle) == 0 || len(encryptedBundle) > 1<<20 || len(signature) != 64 ||
		len(encryptionPublicKey) != 32 || len(signingPublicKey) != 32 {
		return errPairingInvalid
	}
	if len(source.DeviceSigningPublicKey) != 32 {
		updated, updateErr := s.sessionDAO.Update(ctx, &model.SessionFilter{ID: db.Eq(source.ID)}, map[string]any{
			"device_encryption_public_key": append([]byte(nil), encryptionPublicKey...),
			"device_signing_public_key":    append([]byte(nil), signingPublicKey...),
		})
		if updateErr != nil || updated == 0 {
			return errPairingInvalid
		}
		source.DeviceEncryptionPublicKey = append([]byte(nil), encryptionPublicKey...)
		source.DeviceSigningPublicKey = append([]byte(nil), signingPublicKey...)
	}
	if !bytes.Equal(source.DeviceSigningPublicKey, signingPublicKey) {
		return errPairingInvalid
	}
	target, err := s.findPairingTarget(ctx, ownerID, pairingID)
	if err != nil {
		return err
	}
	if target.SessionID == source.SessionID || target.PairingSourceSessionID != "" ||
		len(source.DeviceSigningPublicKey) != 32 {
		return errPairingInvalid
	}
	if !ed25519.Verify(ed25519.PublicKey(source.DeviceSigningPublicKey), append([]byte(pairingID+"\x00"), encryptedBundle...), signature) {
		return errPairingInvalid
	}
	updated, err := s.sessionDAO.Update(ctx, &model.SessionFilter{
		ID: db.Eq(target.ID), UserID: db.Eq(ownerID),
	}, map[string]any{
		"pairing_source_session_id": source.SessionID,
		"pairing_bundle":            append([]byte(nil), encryptedBundle...),
		"pairing_signature":         append([]byte(nil), signature...),
	})
	if err != nil {
		return fmt.Errorf("approve device pairing: %w", err)
	}
	if updated == 0 {
		return errPairingInvalid
	}
	return nil
}

func (s *Service) CompleteDevicePairing(ctx context.Context, accessToken, pairingID string) (model.DevicePairingBundle, error) {
	target, ownerID, err := s.currentPersistedSession(ctx, accessToken)
	if err != nil {
		return model.DevicePairingBundle{}, err
	}
	if target.PairingID != pairingID || target.PairingSourceSessionID == "" ||
		!target.PairingExpiresAt.Valid || !target.PairingExpiresAt.Time.After(s.currentTime()) {
		return model.DevicePairingBundle{}, errPairingExpired
	}
	source, err := s.sessionDAO.FindOne(ctx, &model.SessionFilter{
		UserID: db.Eq(ownerID), SessionID: db.Eq(target.PairingSourceSessionID),
	})
	if err != nil {
		return model.DevicePairingBundle{}, errPairingInvalid
	}
	if source.RevokedAt.Valid || !source.ExpiresAt.After(s.currentTime()) {
		return model.DevicePairingBundle{}, errPairingInvalid
	}
	bundle := model.DevicePairingBundle{
		EncryptedBundle:        append([]byte(nil), target.PairingBundle...),
		SourceSigningPublicKey: append([]byte(nil), source.DeviceSigningPublicKey...),
		SourceSignature:        append([]byte(nil), target.PairingSignature...),
		SourceDeviceName:       source.DeviceName,
		ExpiresAt:              target.PairingExpiresAt.Time,
	}
	if len(bundle.EncryptedBundle) == 0 || len(bundle.SourceSigningPublicKey) != 32 || len(bundle.SourceSignature) != 64 {
		return model.DevicePairingBundle{}, errPairingInvalid
	}
	_, err = s.sessionDAO.Update(ctx, &model.SessionFilter{ID: db.Eq(target.ID)}, map[string]any{
		"pairing_id": "", "pairing_expires_at": sql.NullTime{},
		"pairing_source_session_id": "", "pairing_bundle": nil, "pairing_signature": nil,
	})
	if err != nil {
		return model.DevicePairingBundle{}, fmt.Errorf("complete device pairing: %w", err)
	}
	return bundle, nil
}

func (s *Service) currentPersistedSession(ctx context.Context, accessToken string) (*model.Session, int64, error) {
	if s.sessionDAO == nil {
		return nil, 0, errPairingUnavailable
	}
	claims, err := s.parseToken(accessToken, accessTokenType)
	if err != nil {
		return nil, 0, user.ErrInvalidSession
	}
	session, err := s.sessionDAO.FindOne(ctx, &model.SessionFilter{SessionID: db.Eq(claims.SessionID)})
	if err != nil || session == nil || session.RevokedAt.Valid || !session.ExpiresAt.After(s.currentTime()) {
		return nil, 0, user.ErrInvalidSession
	}
	userRecord, err := s.findUser(ctx, claims.Subject)
	if err != nil {
		return nil, 0, err
	}
	return session, userRecord.ID, nil
}

func (s *Service) findPairingTarget(ctx context.Context, ownerID int64, pairingID string) (*model.Session, error) {
	if len(pairingID) < 20 {
		return nil, errPairingInvalid
	}
	rows, err := s.sessionDAO.Find(ctx, &model.SessionFilter{UserID: db.Eq(ownerID)}, db.WithWhere(
		"pairing_id = ? AND pairing_expires_at > ? AND revoked_at IS NULL AND expires_at > ?",
		pairingID, s.currentTime(), s.currentTime(),
	))
	if err != nil {
		return nil, fmt.Errorf("find device pairing: %w", err)
	}
	if len(rows) != 1 || rows[0] == nil || !bytes.Equal([]byte(rows[0].PairingID), []byte(pairingID)) {
		return nil, errPairingExpired
	}
	return rows[0], nil
}
