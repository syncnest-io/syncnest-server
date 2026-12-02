package service

import (
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/syncnest-io/syncnest-server/internal/module/drive"
	"github.com/syncnest-io/syncnest-server/internal/module/drive/model"
	"github.com/syncnest-io/syncnest-server/pkg/db"
	"github.com/syncnest-io/syncnest-server/pkg/storage"
)

const maxUploadFileSize = 10 << 30

func (s *Service) UploadFile(ctx context.Context, params drive.UploadFileParams) (model.Entry, error) {
	params.Name = strings.TrimSpace(params.Name)
	params.MediaType = strings.TrimSpace(params.MediaType)
	params.ExpectedChecksum = strings.ToLower(strings.TrimSpace(params.ExpectedChecksum))
	if err := validateUpload(params); err != nil {
		return model.Entry{}, err
	}
	if err := s.validateParent(ctx, params.OwnerID, params.ParentID); err != nil {
		return model.Entry{}, err
	}
	if err := s.ensureEntryAvailable(ctx, params.OwnerID, params.ParentID, params.Name); err != nil {
		return model.Entry{}, err
	}

	content := io.LimitReader(params.Content, int64(params.ExpectedSize)+1)
	stored, err := s.storage.Put(ctx, content)
	if err != nil {
		return model.Entry{}, fmt.Errorf("store uploaded file: %w", err)
	}
	if stored.Size != params.ExpectedSize || stored.Checksum != params.ExpectedChecksum {
		if stored.Created {
			_ = s.storage.Delete(context.WithoutCancel(ctx), stored.Key)
		}
		return model.Entry{}, drive.ErrChecksumMismatch
	}

	blob, createdBlob, err := s.findOrCreateBlob(ctx, stored)
	if err != nil {
		return model.Entry{}, err
	}
	if !createdBlob && stored.Created && (blob.StorageBackend != "local" || blob.StorageKey != stored.Key) {
		_ = s.storage.Delete(context.WithoutCancel(ctx), stored.Key)
		stored.Created = false
	}
	entry := model.Entry{
		OwnerID:   params.OwnerID,
		ParentID:  params.ParentID,
		Name:      params.Name,
		Kind:      model.EntryKindFile,
		BlobID:    blob.ID,
		Size:      stored.Size,
		MediaType: params.MediaType,
		Revision:  1,
	}
	if !params.ClientUpdatedAt.IsZero() {
		entry.ClientUpdatedAt = sql.NullTime{Time: params.ClientUpdatedAt, Valid: true}
	}
	if err := s.entries.Create(ctx, &entry); err != nil {
		if createdBlob {
			_ = s.blobs.DeleteOne(context.WithoutCancel(ctx), blob)
			if stored.Created {
				_ = s.storage.Delete(context.WithoutCancel(ctx), stored.Key)
			}
		}
		return model.Entry{}, fmt.Errorf("create drive entry: %w", err)
	}
	return entry, nil
}

func validateUpload(params drive.UploadFileParams) error {
	if params.OwnerID <= 0 {
		return fmt.Errorf("%w: owner is required", drive.ErrInvalidUpload)
	}
	if params.ParentID < 0 {
		return fmt.Errorf("%w: invalid parent", drive.ErrInvalidUpload)
	}
	if params.Name == "" || params.Name == "." || params.Name == ".." || strings.ContainsAny(params.Name, `/\\`) || strings.ContainsRune(params.Name, 0) {
		return fmt.Errorf("%w: invalid file name", drive.ErrInvalidUpload)
	}
	if len([]rune(params.Name)) > 255 {
		return fmt.Errorf("%w: file name is too long", drive.ErrInvalidUpload)
	}
	if params.ExpectedSize > maxUploadFileSize {
		return fmt.Errorf("%w: file exceeds maximum size", drive.ErrInvalidUpload)
	}
	checksum, err := hex.DecodeString(params.ExpectedChecksum)
	if err != nil || len(checksum) != 32 {
		return fmt.Errorf("%w: SHA-256 checksum is required", drive.ErrInvalidUpload)
	}
	if params.Content == nil {
		return fmt.Errorf("%w: file content is required", drive.ErrInvalidUpload)
	}
	return nil
}

func (s *Service) validateParent(ctx context.Context, ownerID, parentID int64) error {
	if parentID == 0 {
		return nil
	}
	parent, err := s.entries.FindOne(ctx, &model.EntryFilter{
		ID:      db.Eq(parentID),
		OwnerID: db.Eq(ownerID),
	})
	if db.IsRecordNotFound(err) {
		return fmt.Errorf("%w: parent directory does not exist", drive.ErrInvalidUpload)
	}
	if err != nil {
		return fmt.Errorf("find parent directory: %w", err)
	}
	if parent.Kind != model.EntryKindDirectory {
		return fmt.Errorf("%w: parent is not a directory", drive.ErrInvalidUpload)
	}
	return nil
}

func (s *Service) ensureEntryAvailable(ctx context.Context, ownerID, parentID int64, name string) error {
	_, err := s.entries.FindOne(ctx, &model.EntryFilter{
		OwnerID:  db.Eq(ownerID),
		ParentID: db.Eq(parentID),
		Name:     db.Eq(name),
	})
	if err == nil {
		return drive.ErrEntryExists
	}
	if db.IsRecordNotFound(err) {
		return nil
	}
	return fmt.Errorf("check drive entry: %w", err)
}

func (s *Service) findOrCreateBlob(ctx context.Context, stored storage.StoredObject) (*model.Blob, bool, error) {
	filter := &model.BlobFilter{
		ChecksumAlgorithm: db.Eq("sha256"),
		Checksum:          db.Eq(stored.Checksum),
		Size:              db.Eq(stored.Size),
	}
	blob, err := s.blobs.FindOne(ctx, filter)
	if err == nil {
		if blob.State != model.BlobStateReady {
			return nil, false, errors.New("matching blob is not ready")
		}
		return blob, false, nil
	}
	if !db.IsRecordNotFound(err) {
		return nil, false, fmt.Errorf("find uploaded blob: %w", err)
	}

	now := time.Now()
	blob = &model.Blob{
		ChecksumAlgorithm: "sha256",
		Checksum:          stored.Checksum,
		Size:              stored.Size,
		StorageBackend:    "local",
		StorageKey:        stored.Key,
		ETag:              stored.ETag,
		State:             model.BlobStateReady,
		VerifiedAt:        sql.NullTime{Time: now, Valid: true},
	}
	if err := s.blobs.Create(ctx, blob); err != nil {
		existing, findErr := s.blobs.FindOne(ctx, filter)
		if findErr == nil && existing.State == model.BlobStateReady {
			return existing, false, nil
		}
		return nil, false, fmt.Errorf("create uploaded blob: %w", err)
	}
	return blob, true, nil
}
