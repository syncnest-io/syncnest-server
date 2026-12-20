package model

import "context"

type versionKey struct{}

// WithEncryptionVersion identifies a mutation from an E2EE-aware client.
// Unversioned requests can only mutate plaintext folders.
func WithEncryptionVersion(ctx context.Context, version uint32) context.Context {
	if version == 0 {
		return ctx
	}
	return context.WithValue(ctx, versionKey{}, version)
}

func EncryptionVersion(ctx context.Context) uint32 {
	v, _ := ctx.Value(versionKey{}).(uint32)
	return v
}
