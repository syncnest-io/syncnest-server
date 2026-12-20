package model

import "time"

type DevicePairing struct {
	ID        string
	ExpiresAt time.Time
}

type DevicePairingTarget struct {
	ID                  string
	DeviceName          string
	EncryptionPublicKey []byte
	SigningPublicKey    []byte
	ExpiresAt           time.Time
}

type DevicePairingBundle struct {
	EncryptedBundle        []byte
	SourceSigningPublicKey []byte
	SourceSignature        []byte
	SourceDeviceName       string
	ExpiresAt              time.Time
}
