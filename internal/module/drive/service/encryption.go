package service

import (
	"context"
	"github.com/syncnest-io/syncnest-server/internal/module/drive/model"
	"regexp"
)

var encryptedName = regexp.MustCompile("^sn1_[A-Z2-7]{28,508}$")

func validMutation(ctx context.Context, folder *model.Folder, name string) bool {
	version := model.EncryptionVersion(ctx)
	if len(folder.KeyEnvelope) == 0 {
		return version == 0 && len([]rune(name)) <= 255
	}
	return version == 1 && (name == "" || encryptedName.MatchString(name))
}

func validUploadMode(ctx context.Context, root *model.Folder, params model.PrepareUploadParams) bool {
	if !validMutation(ctx, root, params.Name) {
		return false
	}
	metadata := params.EncryptedMetadata
	if len(root.KeyEnvelope) == 0 {
		return len(metadata) == 0
	}
	return len(metadata) >= 41 && len(metadata) <= 4096 && metadata[0] == 1 &&
		params.MediaType == "application/octet-stream" && params.ClientUpdatedAt.IsZero() && params.ExpectedSize >= 16
}
