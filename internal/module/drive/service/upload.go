package service

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/syncnest-io/syncnest-server/internal/module/drive"
	"github.com/syncnest-io/syncnest-server/internal/module/drive/model"
	"github.com/syncnest-io/syncnest-server/pkg/db"
	"github.com/syncnest-io/syncnest-server/pkg/storage"
)

const (
	maxUploadFileSize = 10 << 30
	uploadSessionTTL  = time.Hour
)

func (s *Service) PrepareUpload(ctx context.Context, params model.PrepareUploadParams) (model.UploadSession, error) {
	params.Name = strings.TrimSpace(params.Name)
	params.MediaType = strings.TrimSpace(params.MediaType)
	params.ExpectedChecksum = strings.ToLower(strings.TrimSpace(params.ExpectedChecksum))
	params.ExpectedContentHash = strings.ToLower(strings.TrimSpace(params.ExpectedContentHash))
	if err := validatePrepareUpload(params); err != nil {
		return model.UploadSession{}, err
	}
	// An identical request that is still open belongs to a paused transfer.
	// Returning the stored session lets the client continue from the offset the
	// server already accepted instead of restarting the upload.
	if resumed, ok, err := s.resumableUploadSession(ctx, params); err != nil {
		return model.UploadSession{}, err
	} else if ok {
		return *resumed, nil
	}
	policy, err := s.policy(ctx, params.OwnerID)
	if err != nil {
		return model.UploadSession{}, fmt.Errorf("load user upload policy: %w", err)
	}
	if policy.MaxFileSizeBytes > 0 && params.ExpectedSize > policy.MaxFileSizeBytes {
		return model.UploadSession{}, fmt.Errorf("%w: file exceeds user policy maximum", drive.ErrInvalidUpload)
	}
	if policy.QuotaBytes > 0 {
		summary, summaryErr := s.GetOwnerSummary(ctx, params.OwnerID)
		if summaryErr != nil {
			return model.UploadSession{}, fmt.Errorf("load user quota: %w", summaryErr)
		}
		if params.ExpectedSize > policy.QuotaBytes || summary.StorageBytes > policy.QuotaBytes-params.ExpectedSize {
			return model.UploadSession{}, fmt.Errorf("%w: user storage quota exceeded", drive.ErrInvalidUpload)
		}
	}
	if policy.MaxConcurrentUploads > 0 {
		active, countErr := s.uploadSessions.Count(ctx, &model.UploadSessionFilter{OwnerID: db.Eq(params.OwnerID)}, db.WithWhere("status IN ?", []model.UploadStatus{
			model.UploadStatusInitiated, model.UploadStatusUploading, model.UploadStatusCompleting, model.UploadStatusCommitting,
		}))
		if countErr != nil {
			return model.UploadSession{}, fmt.Errorf("load active upload limit: %w", countErr)
		}
		if active >= int64(policy.MaxConcurrentUploads) {
			return model.UploadSession{}, fmt.Errorf("%w: concurrent upload limit reached", drive.ErrInvalidUpload)
		}
	}
	if policy.DailyUploadBytes > 0 || policy.DailyUploadCount > 0 {
		now := time.Now()
		startOfDay := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
		today, findErr := s.uploadSessions.Find(ctx, &model.UploadSessionFilter{OwnerID: db.Eq(params.OwnerID)}, db.WithWhere("created_at >= ?", startOfDay))
		if findErr != nil {
			return model.UploadSession{}, fmt.Errorf("load daily upload limit: %w", findErr)
		}
		var dailyBytes uint64
		var dailyCount uint32
		for _, session := range today {
			if session == nil || !countsTowardDailyLimit(session.Status) {
				continue
			}
			dailyBytes += session.ExpectedSize
			dailyCount++
		}
		if (policy.DailyUploadBytes > 0 && (params.ExpectedSize > policy.DailyUploadBytes || dailyBytes > policy.DailyUploadBytes-params.ExpectedSize)) ||
			(policy.DailyUploadCount > 0 && dailyCount >= policy.DailyUploadCount) {
			return model.UploadSession{}, fmt.Errorf("%w: daily upload limit reached", drive.ErrInvalidUpload)
		}
	}
	if root, err := s.validateFolder(ctx, params.OwnerID, params.FolderID, drive.ErrInvalidUpload); err != nil {
		return model.UploadSession{}, err
	} else if !validUploadMode(ctx, root, params) {
		return model.UploadSession{}, drive.ErrInvalidUpload
	}
	if _, err := s.validateParent(ctx, params.OwnerID, params.FolderID, params.ParentID, drive.ErrInvalidUpload); err != nil {
		return model.UploadSession{}, err
	}
	if _, err := s.resolveUploadTarget(ctx, params); err != nil {
		return model.UploadSession{}, err
	}

	reusable, err := s.findReusableBlob(ctx, params.ExpectedChecksum, params.ExpectedSize)
	if err != nil {
		return model.UploadSession{}, err
	}

	session := model.UploadSession{
		OwnerID:             params.OwnerID,
		FolderID:            params.FolderID,
		ParentID:            params.ParentID,
		Name:                params.Name,
		MediaType:           params.MediaType,
		EncryptedMetadata:   params.EncryptedMetadata,
		ExpectedSize:        params.ExpectedSize,
		ChecksumAlgorithm:   "sha256",
		ExpectedChecksum:    params.ExpectedChecksum,
		ExpectedEntryID:     params.ExpectedEntryID,
		ExpectedRevision:    params.ExpectedRevision,
		ExpectedContentHash: params.ExpectedContentHash,
		StorageBackend:      "local",
		Status:              model.UploadStatusInitiated,
		ExpiresAt:           time.Now().Add(uploadSessionTTL),
	}
	if reusable != nil {
		// Keep the normal completion path so entry creation/update and revision
		// checks remain identical, but point it at the existing object without
		// requiring a data-plane upload.
		session.ReceivedSize = reusable.Size
		session.StorageUploadID = reusable.ETag
		session.TemporaryKey = reusable.StorageKey
		session.StorageCreated = false
		session.Status = model.UploadStatusCompleting
	}
	if !params.ClientUpdatedAt.IsZero() {
		session.ClientUpdatedAt = sql.NullTime{Time: params.ClientUpdatedAt, Valid: true}
	}
	if err := s.uploadSessions.Create(ctx, &session); err != nil {
		return model.UploadSession{}, fmt.Errorf("create upload session: %w", err)
	}
	return session, nil
}

func countsTowardDailyLimit(status model.UploadStatus) bool {
	switch status {
	case model.UploadStatusInitiated, model.UploadStatusUploading, model.UploadStatusCompleting,
		model.UploadStatusCommitting, model.UploadStatusCompleted:
		return true
	default:
		return false
	}
}

func (s *Service) findReusableBlob(ctx context.Context, checksum string, size uint64) (*model.Blob, error) {
	blob, err := s.blobs.FindOne(ctx, &model.BlobFilter{
		ChecksumAlgorithm: db.Eq("sha256"),
		Checksum:          db.Eq(checksum),
		Size:              db.Eq(size),
	})
	if db.IsRecordNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find reusable uploaded blob: %w", err)
	}
	if blob.State != model.BlobStateReady || blob.StorageKey == "" {
		return nil, nil
	}
	return blob, nil
}

func (s *Service) UploadContent(ctx context.Context, ownerID, uploadID int64, offset, end, total uint64, contentLength int64, content io.Reader) error {
	unlock := s.lockUploadSession(uploadID)
	defer unlock()

	session, err := s.findUploadSession(ctx, ownerID, uploadID)
	if err != nil {
		return err
	}
	switch session.Status {
	case model.UploadStatusCompleted:
		// The content was already accepted; a resumed data-plane request is a
		// no-op so the client can continue straight to CompleteUpload.
		return nil
	case model.UploadStatusCompleting:
		if session.TemporaryKey != "" && session.ReceivedSize >= session.ExpectedSize {
			return nil
		}
		return drive.ErrUploadState
	case model.UploadStatusInitiated, model.UploadStatusUploading:
	default:
		return drive.ErrUploadState
	}
	if err := s.ensureUploadActive(ctx, session); err != nil {
		return err
	}
	if offset > session.ExpectedSize {
		return fmt.Errorf("%w: offset %d exceeds expected size %d", drive.ErrUploadOffset, offset, session.ExpectedSize)
	}
	if contentLength < 0 {
		return fmt.Errorf("%w: Content-Length is required", drive.ErrInvalidUpload)
	}
	if total != 0 {
		if total != session.ExpectedSize || end < offset || end >= total {
			return fmt.Errorf("%w: content range does not match expected size", drive.ErrInvalidUpload)
		}
	}
	expectedLength := session.ExpectedSize - offset
	if total != 0 {
		expectedLength = end - offset + 1
	}
	if uint64(contentLength) != expectedLength {
		return fmt.Errorf("%w: content length %d does not match expected range length %d", drive.ErrInvalidUpload, contentLength, expectedLength)
	}

	partialKey := uploadPartialKey(session)
	stored, err := s.storage.PartialSize(ctx, partialKey)
	if err != nil {
		return fmt.Errorf("read upload progress: %w", err)
	}
	if offset > stored {
		return fmt.Errorf("%w: server stored %d bytes but client resumed at %d", drive.ErrUploadOffset, stored, offset)
	}

	updated, err := s.uploadSessions.Update(ctx, &model.UploadSessionFilter{
		ID: db.Eq(session.ID), OwnerID: db.Eq(ownerID), Status: db.Eq(session.Status),
	}, map[string]any{"status": model.UploadStatusUploading})
	if err != nil {
		return fmt.Errorf("start upload content: %w", err)
	}
	if updated == 0 {
		return drive.ErrUploadState
	}

	writer, err := s.storage.OpenPartial(ctx, partialKey, offset)
	if err != nil {
		s.resetUploadProgress(context.WithoutCancel(ctx), session, offset)
		return fmt.Errorf("open upload buffer: %w", err)
	}
	written, copyErr := copyUploadContent(ctx, writer, io.LimitReader(content, int64(session.ExpectedSize-offset)))
	closeErr := writer.Close()
	// The persisted buffer, not the copy result, is the resumable offset: bytes
	// written before a cancelled request are still usable by the next attempt.
	received := offset + uint64(written)
	if size, sizeErr := s.storage.PartialSize(context.WithoutCancel(ctx), partialKey); sizeErr == nil {
		received = size
	}
	if copyErr != nil || closeErr != nil {
		s.resetUploadProgress(context.WithoutCancel(ctx), session, received)
		if copyErr != nil {
			return fmt.Errorf("receive upload content: %w", copyErr)
		}
		return fmt.Errorf("flush upload content: %w", closeErr)
	}
	if received < session.ExpectedSize {
		s.resetUploadProgress(context.WithoutCancel(ctx), session, received)
		return fmt.Errorf("%w: received %d of %d bytes", drive.ErrUploadIncomplete, received, session.ExpectedSize)
	}

	object, err := s.storage.CommitPartial(ctx, partialKey)
	if err != nil {
		s.resetUploadProgress(context.WithoutCancel(ctx), session, received)
		return fmt.Errorf("commit uploaded file: %w", err)
	}
	if object.Size != session.ExpectedSize || object.Checksum != session.ExpectedChecksum {
		if object.Created {
			_ = s.storage.Delete(context.WithoutCancel(ctx), object.Key)
		}
		_, _ = s.uploadSessions.Update(context.WithoutCancel(ctx), &model.UploadSessionFilter{
			ID: db.Eq(session.ID), OwnerID: db.Eq(ownerID), Status: db.Eq(model.UploadStatusUploading),
		}, map[string]any{"status": model.UploadStatusFailed, "received_size": received})
		return drive.ErrChecksumMismatch
	}
	// Register the object before publishing its key on the session. The Blob row
	// is the durable reservation that prevents an abort from deleting a reused
	// content-addressed object while another upload is still completing.
	blob, _, err := s.findOrCreateBlob(ctx, object)
	if err != nil {
		if object.Created {
			_ = s.storage.Delete(context.WithoutCancel(ctx), object.Key)
		}
		_, _ = s.uploadSessions.Update(context.WithoutCancel(ctx), &model.UploadSessionFilter{
			ID: db.Eq(session.ID), OwnerID: db.Eq(ownerID), Status: db.Eq(model.UploadStatusUploading),
		}, map[string]any{"status": model.UploadStatusFailed})
		return fmt.Errorf("record uploaded object: %w", err)
	}
	if object.Created && (blob.StorageBackend != "local" || blob.StorageKey != object.Key) {
		_ = s.storage.Delete(context.WithoutCancel(ctx), object.Key)
	}
	updated, err = s.uploadSessions.Update(ctx, &model.UploadSessionFilter{
		ID: db.Eq(session.ID), OwnerID: db.Eq(ownerID), Status: db.Eq(model.UploadStatusUploading),
	}, map[string]any{
		"received_size":     object.Size,
		"storage_upload_id": object.ETag,
		"temporary_key":     object.Key,
		"storage_created":   object.Created,
		"status":            model.UploadStatusCompleting,
	})
	if err != nil || updated == 0 {
		if err != nil && object.Created && (blob.StorageBackend != "local" || blob.StorageKey != object.Key) {
			_ = s.storage.Delete(context.WithoutCancel(ctx), object.Key)
		}
		if err != nil {
			return fmt.Errorf("record uploaded content: %w", err)
		}
		return drive.ErrUploadState
	}
	return nil
}

// resumableUploadSessionStatuses lists sessions a paused transfer may resume.
var resumableUploadSessionStatuses = []model.UploadStatus{
	model.UploadStatusInitiated,
	model.UploadStatusUploading,
	model.UploadStatusCompleting,
	model.UploadStatusCommitting,
}

// resumableUploadSession finds an earlier session for the exact same request.
// Matching every immutable precondition keeps unrelated uploads of the same
// file apart while still letting a paused transfer continue after a restart.
func (s *Service) resumableUploadSession(ctx context.Context, params model.PrepareUploadParams) (*model.UploadSession, bool, error) {
	sessions, err := s.uploadSessions.Find(ctx, &model.UploadSessionFilter{OwnerID: db.Eq(params.OwnerID)}, db.WithWhere(
		`folder_id = ? AND parent_id = ? AND name = ? AND expected_size = ? AND expected_checksum = ? AND
		 expected_entry_id = ? AND expected_revision = ? AND expected_content_hash = ? AND status IN ?`,
		params.FolderID, params.ParentID, params.Name, params.ExpectedSize, params.ExpectedChecksum,
		params.ExpectedEntryID, params.ExpectedRevision, params.ExpectedContentHash, resumableUploadSessionStatuses,
	), db.WithOrder("-id", nil))
	if err != nil {
		return nil, false, fmt.Errorf("find resumable upload session: %w", err)
	}
	expectedUpdatedAt := sql.NullTime{}
	if !params.ClientUpdatedAt.IsZero() {
		expectedUpdatedAt = sql.NullTime{Time: params.ClientUpdatedAt, Valid: true}
	}
	for _, session := range sessions {
		if session == nil || !bytes.Equal(session.EncryptedMetadata, params.EncryptedMetadata) || !sameClientUpdatedAt(session.ClientUpdatedAt, expectedUpdatedAt) {
			continue
		}
		switch session.Status {
		case model.UploadStatusCommitting:
			entry, recovered, recoverErr := s.recoverCommittedUpload(ctx, session)
			if recoverErr != nil {
				return nil, false, recoverErr
			}
			if recovered && entry.ContentHash == params.ExpectedChecksum && entry.Size == params.ExpectedSize {
				session.Status = model.UploadStatusCompleted
				session.ReceivedSize = session.ExpectedSize
				return session, true, nil
			}
		case model.UploadStatusCompleting:
			if !session.ExpiresAt.After(time.Now()) {
				s.expireUploadSession(ctx, session)
				continue
			}
			if session.ReceivedSize != session.ExpectedSize {
				session.ReceivedSize = session.ExpectedSize
			}
			return session, true, nil
		default:
			if !session.ExpiresAt.After(time.Now()) {
				s.expireUploadSession(ctx, session)
				continue
			}
			if _, err := s.resolveUploadTarget(ctx, params); err != nil {
				// The remote side changed while the transfer was paused; fall
				// through so the fresh prepare reports the same conflict.
				return nil, false, err
			}
			received, sizeErr := s.storage.PartialSize(ctx, uploadPartialKey(session))
			if sizeErr != nil {
				return nil, false, fmt.Errorf("read upload progress: %w", sizeErr)
			}
			session.ReceivedSize = received
			return session, true, nil
		}
	}
	return nil, false, nil
}

func uploadPartialKey(session *model.UploadSession) string {
	return fmt.Sprintf("%d/%d", session.OwnerID, session.ID)
}

// resetUploadProgress returns the session to a writable state after a cancelled
// or incomplete attempt while keeping the bytes stored so far.
func (s *Service) resetUploadProgress(ctx context.Context, session *model.UploadSession, received uint64) {
	_, _ = s.uploadSessions.Update(ctx, &model.UploadSessionFilter{
		ID: db.Eq(session.ID), OwnerID: db.Eq(session.OwnerID), Status: db.Eq(model.UploadStatusUploading),
	}, map[string]any{"status": model.UploadStatusInitiated, "received_size": received})
}

func (s *Service) expireUploadSession(ctx context.Context, session *model.UploadSession) {
	_, _ = s.uploadSessions.Update(ctx, &model.UploadSessionFilter{
		ID: db.Eq(session.ID), OwnerID: db.Eq(session.OwnerID), Status: db.Eq(session.Status),
	}, map[string]any{"status": model.UploadStatusExpired})
	_ = s.storage.DeletePartial(context.WithoutCancel(ctx), uploadPartialKey(session))
}

func (s *Service) lockUploadSession(uploadID int64) func() {
	if uploadID <= 0 {
		return func() {}
	}
	value, _ := s.uploadLocks.LoadOrStore(uploadID, &sync.Mutex{})
	mutex, ok := value.(*sync.Mutex)
	if !ok {
		return func() {}
	}
	mutex.Lock()
	return mutex.Unlock
}

func copyUploadContent(ctx context.Context, destination io.Writer, source io.Reader) (int64, error) {
	buffer := make([]byte, 128*1024)
	var written int64
	for {
		if err := ctx.Err(); err != nil {
			return written, err
		}
		read, readErr := source.Read(buffer)
		if read > 0 {
			count, writeErr := destination.Write(buffer[:read])
			written += int64(count)
			if writeErr != nil {
				return written, writeErr
			}
			if count != read {
				return written, io.ErrShortWrite
			}
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				return written, nil
			}
			return written, readErr
		}
	}
}

func (s *Service) CompleteUpload(ctx context.Context, ownerID, uploadID int64) (model.Entry, error) {
	session, err := s.findUploadSession(ctx, ownerID, uploadID)
	if err != nil {
		return model.Entry{}, err
	}
	if session.Status == model.UploadStatusCompleted {
		return s.completedUploadEntry(ctx, session)
	}
	if session.Status == model.UploadStatusCommitting {
		entry, recovered, recoverErr := s.recoverCommittedUpload(ctx, session)
		if recoverErr != nil {
			return model.Entry{}, recoverErr
		}
		if recovered {
			return entry, nil
		}
		return model.Entry{}, drive.ErrUploadState
	}
	if err := s.ensureUploadActive(ctx, session); err != nil {
		return model.Entry{}, err
	}
	if session.Status != model.UploadStatusCompleting || session.TemporaryKey == "" || session.ReceivedSize != session.ExpectedSize {
		return model.Entry{}, drive.ErrUploadState
	}

	params := uploadParamsFromSession(session)
	existing, resolveErr := s.resolveUploadTarget(ctx, params)
	claimed, err := s.uploadSessions.Update(ctx, &model.UploadSessionFilter{
		ID: db.Eq(session.ID), OwnerID: db.Eq(ownerID), Status: db.Eq(model.UploadStatusCompleting),
	}, map[string]any{"status": model.UploadStatusCommitting})
	if err != nil {
		return model.Entry{}, fmt.Errorf("claim upload completion: %w", err)
	}
	if claimed == 0 {
		current, findErr := s.findUploadSession(ctx, ownerID, uploadID)
		if findErr != nil {
			return model.Entry{}, findErr
		}
		if current.Status == model.UploadStatusCompleted {
			return s.completedUploadEntry(ctx, current)
		}
		return model.Entry{}, drive.ErrUploadState
	}
	session.Status = model.UploadStatusCommitting
	if resolveErr != nil {
		if errors.Is(resolveErr, drive.ErrEntryExists) || errors.Is(resolveErr, drive.ErrRevisionConflict) {
			entry, recovered, recoverErr := s.recoverCommittedUpload(ctx, session)
			if recoverErr != nil {
				return model.Entry{}, recoverErr
			}
			if recovered {
				return entry, nil
			}
		}
		_, _ = s.uploadSessions.Update(ctx, &model.UploadSessionFilter{
			ID: db.Eq(session.ID), OwnerID: db.Eq(ownerID), Status: db.Eq(model.UploadStatusCommitting),
		}, map[string]any{"status": model.UploadStatusCompleting})
		return model.Entry{}, resolveErr
	}
	stored := storage.StoredObject{
		Key: session.TemporaryKey, ETag: session.StorageUploadID,
		Checksum: session.ExpectedChecksum, Size: session.ReceivedSize,
		Created: session.StorageCreated,
	}

	blob, createdBlob, err := s.findOrCreateBlob(ctx, stored)
	if err != nil {
		_, _ = s.uploadSessions.Update(ctx, &model.UploadSessionFilter{
			ID: db.Eq(session.ID), OwnerID: db.Eq(ownerID), Status: db.Eq(model.UploadStatusCommitting),
		}, map[string]any{"status": model.UploadStatusCompleting})
		return model.Entry{}, err
	}
	if !createdBlob && stored.Created && (blob.StorageBackend != "local" || blob.StorageKey != stored.Key) {
		_ = s.storage.Delete(context.WithoutCancel(ctx), stored.Key)
	}
	entry, err := s.commitUploadEntry(ctx, params, existing, blob, stored)
	if err != nil {
		return model.Entry{}, err
	}
	if err := s.markUploadCompleted(ctx, session, entry.ID, blob.ID); err != nil {
		return model.Entry{}, err
	}
	return entry, nil
}

func (s *Service) AbortUpload(ctx context.Context, ownerID, uploadID int64) error {
	session, err := s.findUploadSession(ctx, ownerID, uploadID)
	if err != nil {
		return err
	}
	if session.Status == model.UploadStatusAborted {
		return s.cleanupAbortedUpload(ctx, session)
	}
	if session.Status == model.UploadStatusCompleted || session.Status == model.UploadStatusCommitting {
		return drive.ErrUploadState
	}
	claimed, err := s.uploadSessions.Update(ctx, &model.UploadSessionFilter{
		ID: db.Eq(session.ID), OwnerID: db.Eq(ownerID), Status: db.Eq(session.Status),
	}, map[string]any{"status": model.UploadStatusAborted})
	if err != nil {
		return fmt.Errorf("abort upload session: %w", err)
	}
	if claimed == 0 {
		current, findErr := s.findUploadSession(ctx, ownerID, uploadID)
		if findErr != nil {
			return findErr
		}
		if current.Status == model.UploadStatusAborted {
			return s.cleanupAbortedUpload(ctx, current)
		}
		return drive.ErrUploadState
	}
	session.Status = model.UploadStatusAborted
	return s.cleanupAbortedUpload(ctx, session)
}

func (s *Service) cleanupAbortedUpload(ctx context.Context, session *model.UploadSession) error {
	// Drop any resumable buffer left behind by a paused transfer. The buffer key
	// does not depend on whether content was already committed, and deleting a
	// missing buffer is a no-op.
	_ = s.storage.DeletePartial(context.WithoutCancel(ctx), uploadPartialKey(session))
	if session.StorageCreated && session.TemporaryKey != "" {
		_, err := s.blobs.FindOne(ctx, &model.BlobFilter{
			StorageBackend: db.Eq(session.StorageBackend),
			StorageKey:     db.Eq(session.TemporaryKey),
		})
		if err != nil && !db.IsRecordNotFound(err) {
			return fmt.Errorf("check aborted upload object: %w", err)
		}
		if db.IsRecordNotFound(err) {
			referenced, findErr := s.hasActiveUploadReference(ctx, session)
			if findErr != nil {
				return findErr
			}
			if referenced {
				return nil
			}
			if err := s.storage.Delete(ctx, session.TemporaryKey); err != nil {
				return fmt.Errorf("delete aborted upload: %w", err)
			}
		}
	}
	return nil
}

// hasActiveUploadReference covers the interval before a reused object has a
// Blob row. Matching the expected digest also protects a session that has been
// prepared but has not yet recorded its storage key.
func (s *Service) hasActiveUploadReference(ctx context.Context, session *model.UploadSession) (bool, error) {
	activeStatuses := []model.UploadStatus{
		model.UploadStatusInitiated,
		model.UploadStatusUploading,
		model.UploadStatusCompleting,
		model.UploadStatusCommitting,
	}
	references, err := s.uploadSessions.Find(ctx, nil, db.WithWhere(
		`id <> ? AND status IN ? AND (
			(storage_backend = ? AND temporary_key = ?) OR
			(checksum_algorithm = ? AND expected_checksum = ? AND expected_size = ?)
		)`,
		session.ID, activeStatuses,
		session.StorageBackend, session.TemporaryKey,
		session.ChecksumAlgorithm, session.ExpectedChecksum, session.ExpectedSize,
	))
	if err != nil {
		return false, fmt.Errorf("check active upload references: %w", err)
	}
	return len(references) > 0, nil
}

func (s *Service) commitUploadEntry(ctx context.Context, params model.PrepareUploadParams, existing *model.Entry, blob *model.Blob, stored storage.StoredObject) (model.Entry, error) {
	entry := model.Entry{
		OwnerID:           params.OwnerID,
		FolderID:          params.FolderID,
		ParentID:          params.ParentID,
		Name:              params.Name,
		Kind:              model.EntryKindFile,
		BlobID:            blob.ID,
		Size:              stored.Size,
		MediaType:         params.MediaType,
		EncryptedMetadata: params.EncryptedMetadata,
		Revision:          1,
		ContentHash:       stored.Checksum,
	}
	if !params.ClientUpdatedAt.IsZero() {
		entry.ClientUpdatedAt = sql.NullTime{Time: params.ClientUpdatedAt, Valid: true}
	}
	relativePath, err := s.entryRelativePath(ctx, params.OwnerID, params.FolderID, &entry)
	if err != nil {
		return model.Entry{}, err
	}
	if existing == nil {
		change := &model.EntryChange{
			RelativePath: relativePath,
			Kind:         model.EntryChangeKindCreated,
			ChangedAt:    time.Now().UTC(),
		}
		if err := s.entries.CreateWithChange(ctx, &entry, change); err != nil {
			return model.Entry{}, fmt.Errorf("create drive entry: %w", err)
		}
		return entry, nil
	}

	clientUpdatedAt := any(nil)
	if !params.ClientUpdatedAt.IsZero() {
		clientUpdatedAt = params.ClientUpdatedAt
	}
	nextRevision := existing.Revision + 1
	change := &model.EntryChange{
		OwnerID:      params.OwnerID,
		FolderID:     params.FolderID,
		EntryID:      existing.ID,
		EntryKind:    model.EntryKindFile,
		Revision:     nextRevision,
		RelativePath: relativePath,
		Kind:         model.EntryChangeKindUpdated,
		ChangedAt:    time.Now().UTC(),
	}
	updated, err := s.entries.UpdateWithChange(ctx, &model.EntryFilter{
		ID:       db.Eq(existing.ID),
		OwnerID:  db.Eq(params.OwnerID),
		FolderID: db.Eq(params.FolderID),
		ParentID: db.Eq(params.ParentID),
		Name:     db.Eq(params.Name),
		Revision: db.Eq(params.ExpectedRevision),
	}, map[string]any{
		"blob_id":            blob.ID,
		"size":               stored.Size,
		"media_type":         params.MediaType,
		"encrypted_metadata": params.EncryptedMetadata,
		"revision":           nextRevision,
		"client_updated_at":  clientUpdatedAt,
	}, change)
	if err != nil {
		return model.Entry{}, fmt.Errorf("update drive entry: %w", err)
	}
	if updated == 0 {
		return model.Entry{}, drive.ErrRevisionConflict
	}
	existing.BlobID = blob.ID
	existing.Size = stored.Size
	existing.MediaType = params.MediaType
	existing.EncryptedMetadata = params.EncryptedMetadata
	existing.Revision = nextRevision
	existing.ClientUpdatedAt = entry.ClientUpdatedAt
	existing.ContentHash = stored.Checksum
	return *existing, nil
}

func (s *Service) resolveUploadTarget(ctx context.Context, params model.PrepareUploadParams) (*model.Entry, error) {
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

func validatePrepareUpload(params model.PrepareUploadParams) error {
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
	return nil
}

func (s *Service) findUploadSession(ctx context.Context, ownerID, uploadID int64) (*model.UploadSession, error) {
	if ownerID <= 0 || uploadID <= 0 {
		return nil, drive.ErrUploadNotFound
	}
	session, err := s.uploadSessions.FindOne(ctx, &model.UploadSessionFilter{ID: db.Eq(uploadID), OwnerID: db.Eq(ownerID)})
	if db.IsRecordNotFound(err) {
		return nil, drive.ErrUploadNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find upload session: %w", err)
	}
	return session, nil
}

func (s *Service) ensureUploadActive(ctx context.Context, session *model.UploadSession) error {
	if !session.ExpiresAt.After(time.Now()) {
		// Route through the single expiry helper so an expired session also drops
		// its resumable buffer instead of leaking it in storage.
		s.expireUploadSession(ctx, session)
		return drive.ErrUploadExpired
	}
	return nil
}

func uploadParamsFromSession(session *model.UploadSession) model.PrepareUploadParams {
	params := model.PrepareUploadParams{
		OwnerID: session.OwnerID, FolderID: session.FolderID, ParentID: session.ParentID,
		EncryptedMetadata: session.EncryptedMetadata, Name: session.Name, MediaType: session.MediaType, ExpectedSize: session.ExpectedSize,
		ExpectedChecksum: session.ExpectedChecksum, ExpectedEntryID: session.ExpectedEntryID,
		ExpectedRevision: session.ExpectedRevision, ExpectedContentHash: session.ExpectedContentHash,
	}
	if session.ClientUpdatedAt.Valid {
		params.ClientUpdatedAt = session.ClientUpdatedAt.Time
	}
	return params
}

func (s *Service) completedUploadEntry(ctx context.Context, session *model.UploadSession) (model.Entry, error) {
	if session.EntryID == 0 {
		return model.Entry{}, drive.ErrUploadState
	}
	entry, err := s.entries.FindOneByID(ctx, session.EntryID)
	if err != nil {
		return model.Entry{}, fmt.Errorf("find completed upload entry: %w", err)
	}
	if entry.OwnerID != session.OwnerID || entry.BlobID == 0 {
		return model.Entry{}, drive.ErrUploadState
	}
	blob, err := s.blobs.FindOneByID(ctx, entry.BlobID)
	if err != nil {
		return model.Entry{}, fmt.Errorf("find completed upload blob: %w", err)
	}
	entry.ContentHash = blob.Checksum
	entry.Size = blob.Size
	return *entry, nil
}

// recoverCommittedUpload closes the small window where the entry commit
// succeeded but persisting the completed session failed. Matching every
// immutable upload precondition prevents an unrelated newer version from being
// claimed by this session.
func (s *Service) recoverCommittedUpload(ctx context.Context, session *model.UploadSession) (model.Entry, bool, error) {
	entry, err := s.entries.FindOne(ctx, &model.EntryFilter{
		OwnerID:  db.Eq(session.OwnerID),
		FolderID: db.Eq(session.FolderID),
		ParentID: db.Eq(session.ParentID),
		Name:     db.Eq(session.Name),
	})
	if db.IsRecordNotFound(err) {
		return model.Entry{}, false, nil
	}
	if err != nil {
		return model.Entry{}, false, fmt.Errorf("find committed upload entry: %w", err)
	}
	wantRevision := uint64(1)
	if session.ExpectedRevision > 0 {
		wantRevision = session.ExpectedRevision + 1
		if entry.ID != session.ExpectedEntryID {
			return model.Entry{}, false, nil
		}
	}
	if entry.Kind != model.EntryKindFile || entry.Revision != wantRevision || entry.BlobID == 0 ||
		!bytes.Equal(entry.EncryptedMetadata, session.EncryptedMetadata) || entry.MediaType != session.MediaType || entry.Size != session.ExpectedSize ||
		!sameClientUpdatedAt(entry.ClientUpdatedAt, session.ClientUpdatedAt) {
		return model.Entry{}, false, nil
	}
	blob, err := s.blobs.FindOneByID(ctx, entry.BlobID)
	if err != nil {
		return model.Entry{}, false, fmt.Errorf("find committed upload blob: %w", err)
	}
	if blob.State != model.BlobStateReady || blob.ChecksumAlgorithm != session.ChecksumAlgorithm ||
		blob.Checksum != session.ExpectedChecksum || blob.Size != session.ExpectedSize {
		return model.Entry{}, false, nil
	}
	if err := s.markUploadCompleted(ctx, session, entry.ID, blob.ID); err != nil {
		return model.Entry{}, false, err
	}
	entry.ContentHash = blob.Checksum
	entry.Size = blob.Size
	return *entry, true, nil
}

func (s *Service) markUploadCompleted(ctx context.Context, session *model.UploadSession, entryID, blobID int64) error {
	updated, err := s.uploadSessions.Update(ctx, &model.UploadSessionFilter{
		ID: db.Eq(session.ID), OwnerID: db.Eq(session.OwnerID), Status: db.Eq(model.UploadStatusCommitting),
	}, map[string]any{
		"status": model.UploadStatusCompleted, "completed_at": time.Now(),
		"entry_id": entryID, "blob_id": blobID,
	})
	if err != nil {
		return fmt.Errorf("complete upload session: %w", err)
	}
	if updated == 0 {
		return drive.ErrUploadState
	}
	return nil
}

// clientUpdatedAtTolerance absorbs the precision loss of the persisted column.
// client_updated_at is datetime(3), so MySQL rounds the nanosecond file
// timestamps sent by clients to milliseconds. Comparing the rounded value with
// the original one exactly never matches, which made every resume prepare a
// fresh session and restart the upload from zero.
const clientUpdatedAtTolerance = time.Millisecond

func sameClientUpdatedAt(left, right sql.NullTime) bool {
	if left.Valid != right.Valid {
		return false
	}
	if !left.Valid {
		return true
	}
	delta := left.Time.Sub(right.Time)
	return delta > -clientUpdatedAtTolerance && delta < clientUpdatedAtTolerance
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
