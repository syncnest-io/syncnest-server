package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"strings"

	"github.com/syncnest-io/syncnest-server/internal/module/drive"
	"github.com/syncnest-io/syncnest-server/internal/module/drive/model"
	"github.com/syncnest-io/syncnest-server/pkg/db"
	"github.com/syncnest-io/syncnest-server/pkg/storage"
)

const (
	gridBlobVariant      = "grid-v1"
	maxBlobVariantBytes  = 1 << 20
	maxBlobVariantEdge   = 512
	maxBlobVariantPixels = maxBlobVariantEdge * maxBlobVariantEdge
)

func (s *Service) PutBlobVariant(ctx context.Context, ownerID int64, params model.PutBlobVariantParams) (model.BlobVariant, error) {
	params.ContentHash = strings.ToLower(strings.TrimSpace(params.ContentHash))
	if model.EncryptionVersion(ctx) == 1 {
		if params.EntryID <= 0 || params.EntryRevision == 0 || params.Variant != gridBlobVariant || params.MediaType != "application/octet-stream" || params.Width != 0 || params.Height != 0 || len(params.Content) < 41 || len(params.Content) > maxBlobVariantBytes || fmt.Sprintf("%x", sha256.Sum256(params.Content)) != params.ContentHash {
			return model.BlobVariant{}, drive.ErrInvalidBlobVariant
		}
	} else if err := validateBlobVariant(params); err != nil {
		return model.BlobVariant{}, err
	}
	entry, err := s.entries.FindOne(ctx, &model.EntryFilter{
		ID: db.Eq(params.EntryID), OwnerID: db.Eq(ownerID), Revision: db.Eq(params.EntryRevision),
	})
	if db.IsRecordNotFound(err) {
		return model.BlobVariant{}, drive.ErrEntryNotFound
	}
	if err != nil {
		return model.BlobVariant{}, fmt.Errorf("find variant entry: %w", err)
	}
	if model.EncryptionVersion(ctx) > 1 || (len(entry.EncryptedMetadata) > 0) != (model.EncryptionVersion(ctx) == 1) {
		return model.BlobVariant{}, drive.ErrInvalidBlobVariant
	}
	if entry.Kind != model.EntryKindFile || entry.BlobID == 0 {
		return model.BlobVariant{}, drive.ErrInvalidBlobVariant
	}

	filter := &model.BlobVariantFilter{SourceBlobID: db.Eq(entry.BlobID), Variant: db.Eq(params.Variant)}
	existing, err := s.blobVariants.FindOne(ctx, filter)
	if err == nil && existing.State == model.BlobVariantStateReady && existing.BlobID != 0 {
		return *existing, nil
	}
	if err != nil && !db.IsRecordNotFound(err) {
		return model.BlobVariant{}, fmt.Errorf("find blob variant: %w", err)
	}

	stored, err := s.storage.Put(ctx, bytes.NewReader(params.Content))
	if err != nil {
		return model.BlobVariant{}, fmt.Errorf("store blob variant: %w", err)
	}
	if stored.Size != uint64(len(params.Content)) || stored.Checksum != params.ContentHash {
		if stored.Created {
			_ = s.storage.Delete(context.WithoutCancel(ctx), stored.Key)
		}
		return model.BlobVariant{}, drive.ErrChecksumMismatch
	}
	blob, createdBlob, err := s.findOrCreateBlob(ctx, stored)
	if err != nil {
		return model.BlobVariant{}, err
	}
	if !createdBlob && stored.Created && (blob.StorageBackend != "local" || blob.StorageKey != stored.Key) {
		_ = s.storage.Delete(context.WithoutCancel(ctx), stored.Key)
	}

	variant := &model.BlobVariant{
		SourceBlobID: entry.BlobID, Variant: params.Variant, BlobID: blob.ID,
		State: model.BlobVariantStateReady, MediaType: params.MediaType,
		Width: params.Width, Height: params.Height,
	}
	if existing != nil {
		if err := s.blobVariants.UpdateOne(ctx, existing, map[string]any{
			"blob_id": blob.ID, "state": model.BlobVariantStateReady,
			"media_type": params.MediaType, "width": params.Width,
			"height": params.Height, "last_error": "",
		}); err != nil {
			return model.BlobVariant{}, fmt.Errorf("update blob variant: %w", err)
		}
		variant.Model = existing.Model
		return *variant, nil
	}
	if err := s.blobVariants.Create(ctx, variant); err != nil {
		concurrent, findErr := s.blobVariants.FindOne(ctx, filter)
		if findErr == nil && concurrent.State == model.BlobVariantStateReady && concurrent.BlobID != 0 {
			return *concurrent, nil
		}
		return model.BlobVariant{}, fmt.Errorf("create blob variant: %w", err)
	}
	return *variant, nil
}

func (s *Service) GetBlobVariant(ctx context.Context, ownerID, folderID int64, relativePath, variantName string) (model.BlobVariantContent, error) {
	if variantName != gridBlobVariant {
		return model.BlobVariantContent{}, drive.ErrInvalidBlobVariant
	}
	entry, err := s.ResolveDownload(ctx, ownerID, folderID, relativePath)
	if err != nil {
		return model.BlobVariantContent{}, err
	}
	variant, err := s.blobVariants.FindOne(ctx, &model.BlobVariantFilter{
		SourceBlobID: db.Eq(entry.BlobID), Variant: db.Eq(variantName), State: db.Eq(model.BlobVariantStateReady),
	})
	if db.IsRecordNotFound(err) {
		return model.BlobVariantContent{}, drive.ErrBlobVariantNotFound
	}
	if err != nil {
		return model.BlobVariantContent{}, fmt.Errorf("find blob variant: %w", err)
	}
	blob, err := s.blobs.FindOneByID(ctx, variant.BlobID)
	if err != nil || blob.State != model.BlobStateReady || blob.Size > maxBlobVariantBytes {
		if err != nil {
			return model.BlobVariantContent{}, fmt.Errorf("find blob variant content: %w", err)
		}
		return model.BlobVariantContent{}, drive.ErrBlobVariantNotFound
	}
	readerStorage, ok := s.storage.(storage.ObjectReader)
	if !ok {
		return model.BlobVariantContent{}, errors.New("storage backend does not support variant reads")
	}
	content, err := readerStorage.Open(ctx, blob.StorageKey)
	if err != nil {
		return model.BlobVariantContent{}, fmt.Errorf("open blob variant content: %w", err)
	}
	defer content.Close()
	contents, err := io.ReadAll(io.LimitReader(content, maxBlobVariantBytes+1))
	if err != nil {
		return model.BlobVariantContent{}, fmt.Errorf("read blob variant content: %w", err)
	}
	if len(contents) > maxBlobVariantBytes || uint64(len(contents)) != blob.Size {
		return model.BlobVariantContent{}, errors.New("blob variant content size is invalid")
	}
	return model.BlobVariantContent{
		Variant: variant.Variant, Content: contents, MediaType: variant.MediaType,
		Width: variant.Width, Height: variant.Height,
	}, nil
}

func validateBlobVariant(params model.PutBlobVariantParams) error {
	if params.EntryID <= 0 || params.EntryRevision == 0 || params.Variant != gridBlobVariant {
		return drive.ErrInvalidBlobVariant
	}
	if len(params.Content) == 0 || len(params.Content) > maxBlobVariantBytes {
		return drive.ErrInvalidBlobVariant
	}
	if params.MediaType != "image/jpeg" && params.MediaType != "image/png" {
		return drive.ErrInvalidBlobVariant
	}
	digest := sha256.Sum256(params.Content)
	if params.ContentHash != hex.EncodeToString(digest[:]) {
		return drive.ErrChecksumMismatch
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(params.Content))
	if err != nil || config.Width <= 0 || config.Height <= 0 ||
		config.Width > maxBlobVariantEdge || config.Height > maxBlobVariantEdge ||
		config.Width*config.Height > maxBlobVariantPixels ||
		uint32(config.Width) != params.Width || uint32(config.Height) != params.Height {
		return drive.ErrInvalidBlobVariant
	}
	if (format == "jpeg") != (params.MediaType == "image/jpeg") || (format == "png") != (params.MediaType == "image/png") {
		return drive.ErrInvalidBlobVariant
	}
	if _, _, err := image.Decode(bytes.NewReader(params.Content)); err != nil {
		return drive.ErrInvalidBlobVariant
	}
	return nil
}
