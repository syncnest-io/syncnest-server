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

func (s *Service) UploadFile(ctx context.Context, params model.UploadFileParams) (model.Entry, error) {
	params.Name = strings.TrimSpace(params.Name)
	params.MediaType = strings.TrimSpace(params.MediaType)
	params.ExpectedChecksum = strings.ToLower(strings.TrimSpace(params.ExpectedChecksum))
	params.ExpectedContentHash = strings.ToLower(strings.TrimSpace(params.ExpectedContentHash))
	if err := validateUpload(params); err != nil {
		return model.Entry{}, err
	}
	if _, err := s.validateFolder(ctx, params.OwnerID, params.FolderID, drive.ErrInvalidUpload); err != nil {
		return model.Entry{}, err
	}
	if _, err := s.validateParent(ctx, params.OwnerID, params.FolderID, params.ParentID, drive.ErrInvalidUpload); err != nil {
		return model.Entry{}, err
	}
	existing, err := s.resolveUploadTarget(ctx, params)
	if err != nil {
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
		OwnerID:     params.OwnerID,
		FolderID:    params.FolderID,
		ParentID:    params.ParentID,
		Name:        params.Name,
		Kind:        model.EntryKindFile,
		BlobID:      blob.ID,
		Size:        stored.Size,
		MediaType:   params.MediaType,
		Revision:    1,
		ContentHash: stored.Checksum,
	}
	if !params.ClientUpdatedAt.IsZero() {
		entry.ClientUpdatedAt = sql.NullTime{Time: params.ClientUpdatedAt, Valid: true}
	}
	if existing == nil {
		if err := s.entries.Create(ctx, &entry); err != nil {
			return model.Entry{}, fmt.Errorf("create drive entry: %w", err)
		}
		return entry, nil
	}

	clientUpdatedAt := any(nil)
	if !params.ClientUpdatedAt.IsZero() {
		clientUpdatedAt = params.ClientUpdatedAt
	}
	nextRevision := existing.Revision + 1
	updated, err := s.entries.Update(ctx, &model.EntryFilter{
		ID:       db.Eq(existing.ID),
		OwnerID:  db.Eq(params.OwnerID),
		FolderID: db.Eq(params.FolderID),
		ParentID: db.Eq(params.ParentID),
		Name:     db.Eq(params.Name),
		Revision: db.Eq(params.ExpectedRevision),
	}, map[string]any{
		"blob_id":           blob.ID,
		"size":              stored.Size,
		"media_type":        params.MediaType,
		"revision":          nextRevision,
		"client_updated_at": clientUpdatedAt,
	})
	if err != nil {
		return model.Entry{}, fmt.Errorf("update drive entry: %w", err)
	}
	if updated == 0 {
		return model.Entry{}, drive.ErrRevisionConflict
	}
	existing.BlobID = blob.ID
	existing.Size = stored.Size
	existing.MediaType = params.MediaType
	existing.Revision = nextRevision
	existing.ClientUpdatedAt = entry.ClientUpdatedAt
	existing.ContentHash = stored.Checksum
	return *existing, nil
}

func (s *Service) resolveUploadTarget(ctx context.Context, params model.UploadFileParams) (*model.Entry, error) {
	if params.ExpectedRevision == 0 {
		if err := s.ensureEntryAvailable(ctx, params.FolderID, params.ParentID, params.Name); err != nil {
			return nil, err
		}
		return nil, nil
	}

	entry, err := s.entries.FindOne(ctx, &model.EntryFilter{
		ID:       db.Eq(params.ExpectedEntryID),
		OwnerID:  db.Eq(params.OwnerID),
		FolderID: db.Eq(params.FolderID),
		ParentID: db.Eq(params.ParentID),
		Name:     db.Eq(params.Name),
	})
	if db.IsRecordNotFound(err) {
		return nil, drive.ErrRevisionConflict
	}
	if err != nil {
		return nil, fmt.Errorf("find upload target: %w", err)
	}
	if entry.Kind != model.EntryKindFile || entry.Revision != params.ExpectedRevision {
		return nil, drive.ErrRevisionConflict
	}
	blob, err := s.blobs.FindOneByID(ctx, entry.BlobID)
	if err != nil {
		return nil, fmt.Errorf("find upload target content: %w", err)
	}
	if blob.Checksum != params.ExpectedContentHash {
		return nil, drive.ErrRevisionConflict
	}
	return entry, nil
}

func validateUpload(params model.UploadFileParams) error {
	if params.OwnerID <= 0 || params.FolderID <= 0 {
		return fmt.Errorf("%w: owner and folder are required", drive.ErrInvalidUpload)
	}
	if params.ParentID < 0 {
		return fmt.Errorf("%w: invalid parent", drive.ErrInvalidUpload)
	}
	if err := validateEntryName(params.Name, "file", drive.ErrInvalidUpload); err != nil {
		return err
	}
	if params.ExpectedSize > maxUploadFileSize {
		return fmt.Errorf("%w: file exceeds maximum size", drive.ErrInvalidUpload)
	}
	if params.ExpectedRevision == 0 {
		if params.ExpectedEntryID != 0 || params.ExpectedContentHash != "" {
			return fmt.Errorf("%w: expected entry, revision, and hash must be provided together", drive.ErrInvalidUpload)
		}
	} else {
		expectedHash, err := hex.DecodeString(params.ExpectedContentHash)
		if params.ExpectedEntryID == 0 || err != nil || len(expectedHash) != 32 {
			return fmt.Errorf("%w: expected entry, revision, and SHA-256 hash are required", drive.ErrInvalidUpload)
		}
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
