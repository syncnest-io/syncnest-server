package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"io"
	"log"
	"strings"
	"testing"
	"time"

	"github.com/golang/mock/gomock"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/syncnest-io/syncnest-server/internal/module/drive"
	"github.com/syncnest-io/syncnest-server/internal/module/drive/model"
	"github.com/syncnest-io/syncnest-server/pkg/db"
	"github.com/syncnest-io/syncnest-server/pkg/storage"
)

func TestUploadLifecycleCreatesBlobAndEntry(t *testing.T) {
	controller := gomock.NewController(t)
	blobs := drive.NewMockBlobDAO(controller)
	entries := drive.NewMockEntryDAO(controller)
	folders := drive.NewMockFolderDAO(controller)
	sessions := drive.NewMockUploadSessionDAO(controller)
	objectStorage := &fakeStorage{}
	service := &Service{blobs: blobs, entries: entries, folders: folders, uploadSessions: sessions, storage: objectStorage}
	content := "syncnest upload"
	checksum := checksumOf(content)
	modifiedAt := time.Date(2026, 12, 2, 10, 0, 0, 123, time.UTC)

	folders.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(&model.Folder{}, nil)
	gomock.InOrder(
		entries.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(&model.Entry{FolderID: 50, Kind: model.EntryKindDirectory}, nil),
		entries.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(nil, gorm.ErrRecordNotFound),
		blobs.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(nil, gorm.ErrRecordNotFound),
	)
	sessions.EXPECT().Create(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, session *model.UploadSession, _ ...db.Option) error {
		session.ID = 99
		return nil
	})

	sessions.EXPECT().Find(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil, nil)
	session, err := service.PrepareUpload(context.Background(), model.PrepareUploadParams{
		OwnerID: 7, FolderID: 50, ParentID: 12, Name: "notes.txt", MediaType: "text/plain",
		ExpectedSize: uint64(len(content)), ExpectedChecksum: checksum, ClientUpdatedAt: modifiedAt,
	})
	if err != nil {
		t.Fatalf("PrepareUpload() error = %v", err)
	}
	if session.ID != 99 || session.Status != model.UploadStatusInitiated {
		t.Fatalf("session = %#v", session)
	}

	initiated := session
	sessions.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(&initiated, nil)
	sessions.EXPECT().Update(gomock.Any(), gomock.Any(), gomock.Any()).Return(int64(1), nil)
	blobs.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(nil, gorm.ErrRecordNotFound)
	blobs.EXPECT().Create(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, blob *model.Blob, _ ...db.Option) error {
		blob.ID = 10
		return nil
	})
	sessions.EXPECT().Update(gomock.Any(), gomock.Any(), gomock.Any()).Return(int64(1), nil)
	if err := service.UploadContent(context.Background(), 7, session.ID, 0, 0, 0, int64(len(content)), strings.NewReader(content)); err != nil {
		t.Fatalf("UploadContent() error = %v", err)
	}

	completing := session
	completing.Status = model.UploadStatusCompleting
	completing.ReceivedSize = uint64(len(content))
	completing.TemporaryKey = checksum
	completing.StorageUploadID = checksum
	completing.StorageCreated = true
	gomock.InOrder(
		sessions.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(&completing, nil),
		entries.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(nil, gorm.ErrRecordNotFound),
		sessions.EXPECT().Update(gomock.Any(), gomock.Any(), gomock.Any()).Return(int64(1), nil),
		blobs.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(nil, gorm.ErrRecordNotFound),
		blobs.EXPECT().Create(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, blob *model.Blob, _ ...db.Option) error {
			blob.ID = 11
			return nil
		}),
		entries.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(&model.Entry{FolderID: 50, Name: "Projects", Kind: model.EntryKindDirectory}, nil),
		entries.EXPECT().CreateWithChange(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, entry *model.Entry, change *model.EntryChange) error {
			if change.Kind != model.EntryChangeKindCreated || change.RelativePath != "Projects/notes.txt" {
				t.Fatalf("change = %#v", change)
			}
			entry.ID = 22
			return nil
		}),
		sessions.EXPECT().Update(gomock.Any(), gomock.Any(), gomock.Any()).Return(int64(1), nil),
	)

	entry, err := service.CompleteUpload(context.Background(), 7, session.ID)
	if err != nil {
		t.Fatalf("CompleteUpload() error = %v", err)
	}
	if entry.ID != 22 || entry.BlobID != 11 || entry.ContentHash != checksum || entry.Revision != 1 {
		t.Fatalf("entry = %#v", entry)
	}
	if objectStorage.contents != content || objectStorage.deleted != "" {
		t.Fatalf("storage = %#v", objectStorage)
	}
}

func TestPrepareUploadReusesReadyBlob(t *testing.T) {
	controller := gomock.NewController(t)
	blobs := drive.NewMockBlobDAO(controller)
	entries := drive.NewMockEntryDAO(controller)
	folders := drive.NewMockFolderDAO(controller)
	sessions := drive.NewMockUploadSessionDAO(controller)
	service := &Service{blobs: blobs, entries: entries, folders: folders, uploadSessions: sessions}
	content := "already stored"
	checksum := checksumOf(content)

	folders.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(&model.Folder{}, nil)
	gomock.InOrder(
		entries.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(&model.Entry{FolderID: 50, Kind: model.EntryKindDirectory}, nil),
		entries.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(nil, gorm.ErrRecordNotFound),
		blobs.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(&model.Blob{
			Model: db.Model{ID: 11}, ChecksumAlgorithm: "sha256", Checksum: checksum,
			Size: uint64(len(content)), StorageBackend: "local", StorageKey: "aa/" + checksum,
			ETag: checksum, State: model.BlobStateReady,
		}, nil),
		sessions.EXPECT().Create(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, session *model.UploadSession, _ ...db.Option) error {
			session.ID = 99
			if session.Status != model.UploadStatusCompleting || session.ReceivedSize != uint64(len(content)) ||
				session.TemporaryKey != "aa/"+checksum || session.StorageCreated {
				t.Fatalf("reused session = %#v", session)
			}
			return nil
		}),
	)

	sessions.EXPECT().Find(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil, nil)
	session, err := service.PrepareUpload(context.Background(), model.PrepareUploadParams{
		OwnerID: 7, FolderID: 50, ParentID: 12, Name: "notes.txt", ExpectedSize: uint64(len(content)),
		ExpectedChecksum: checksum,
	})
	if err != nil {
		t.Fatalf("PrepareUpload() error = %v", err)
	}
	if session.ID != 99 || session.Status != model.UploadStatusCompleting {
		t.Fatalf("session = %#v", session)
	}
}

func TestUploadContentRejectsChecksumMismatchAndDeletesNewObject(t *testing.T) {
	controller := gomock.NewController(t)
	sessions := drive.NewMockUploadSessionDAO(controller)
	objectStorage := &fakeStorage{}
	service := &Service{uploadSessions: sessions, storage: objectStorage}
	session := &model.UploadSession{
		Model: db.Model{ID: 99}, OwnerID: 7, ExpectedSize: 5,
		ExpectedChecksum: checksumOf("other"), Status: model.UploadStatusInitiated,
		ExpiresAt: time.Now().Add(time.Hour),
	}
	sessions.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(session, nil)
	sessions.EXPECT().Update(gomock.Any(), gomock.Any(), gomock.Any()).Return(int64(1), nil)
	sessions.EXPECT().Update(gomock.Any(), gomock.Any(), gomock.Any()).Return(int64(1), nil)

	err := service.UploadContent(context.Background(), 7, 99, 0, 0, 0, int64(len("notes")), strings.NewReader("notes"))
	if !errors.Is(err, drive.ErrChecksumMismatch) {
		t.Fatalf("UploadContent() error = %v", err)
	}
	if objectStorage.deleted == "" {
		t.Fatal("new object was not deleted")
	}
}

func TestUploadContentRegistersBlobBeforeSessionReference(t *testing.T) {
	controller := gomock.NewController(t)
	blobs := drive.NewMockBlobDAO(controller)
	sessions := drive.NewMockUploadSessionDAO(controller)
	objectStorage := &fakeStorage{}
	service := &Service{blobs: blobs, uploadSessions: sessions, storage: objectStorage}
	content := "notes"
	checksum := checksumOf(content)
	session := &model.UploadSession{
		Model: db.Model{ID: 99}, OwnerID: 7, ExpectedSize: uint64(len(content)),
		ExpectedChecksum: checksum, Status: model.UploadStatusInitiated,
		ExpiresAt: time.Now().Add(time.Hour),
	}
	sessions.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(session, nil)
	sessions.EXPECT().Update(gomock.Any(), gomock.Any(), gomock.Any()).Return(int64(1), nil)
	gomock.InOrder(
		blobs.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(nil, gorm.ErrRecordNotFound),
		blobs.EXPECT().Create(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, blob *model.Blob, _ ...db.Option) error {
			blob.ID = 11
			return nil
		}),
		sessions.EXPECT().Update(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, filter *model.UploadSessionFilter, update map[string]any) (int64, error) {
				if update["temporary_key"] != checksum || update["storage_created"] != true ||
					update["status"] != model.UploadStatusCompleting {
					t.Fatalf("upload session update = %#v", update)
				}
				return 1, nil
			},
		),
	)

	if err := service.UploadContent(context.Background(), 7, 99, 0, 0, 0, int64(len(content)), strings.NewReader(content)); err != nil {
		t.Fatalf("UploadContent() error = %v", err)
	}
	if objectStorage.deleted != "" {
		t.Fatalf("registered object was deleted = %q", objectStorage.deleted)
	}
}

func TestCompleteUploadRecoversAfterSessionMarkerFailure(t *testing.T) {
	controller := gomock.NewController(t)
	blobs := drive.NewMockBlobDAO(controller)
	entries := drive.NewMockEntryDAO(controller)
	sessions := drive.NewMockUploadSessionDAO(controller)
	service := &Service{blobs: blobs, entries: entries, uploadSessions: sessions, storage: &fakeStorage{}}
	checksum := checksumOf("notes")
	modifiedAt := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	session := &model.UploadSession{
		Model: db.Model{ID: 99}, OwnerID: 7, FolderID: 50, ParentID: 12,
		Name: "notes.txt", MediaType: "text/plain", ExpectedSize: 5,
		ReceivedSize: 5, ChecksumAlgorithm: "sha256", ExpectedChecksum: checksum,
		ClientUpdatedAt: sql.NullTime{Time: modifiedAt, Valid: true},
		TemporaryKey:    checksum, StorageCreated: true, Status: model.UploadStatusCompleting,
		ExpiresAt: time.Now().Add(time.Hour),
	}
	entry := &model.Entry{
		Model: db.Model{ID: 22}, OwnerID: 7, FolderID: 50, ParentID: 12,
		Name: "notes.txt", Kind: model.EntryKindFile, BlobID: 11, Size: 5,
		MediaType: "text/plain", Revision: 1,
		ClientUpdatedAt: sql.NullTime{Time: modifiedAt, Valid: true},
	}
	blob := &model.Blob{
		Model: db.Model{ID: 11}, ChecksumAlgorithm: "sha256", Checksum: checksum,
		Size: 5, StorageBackend: "local", StorageKey: checksum, State: model.BlobStateReady,
	}

	gomock.InOrder(
		sessions.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(session, nil),
		entries.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(nil, gorm.ErrRecordNotFound),
		sessions.EXPECT().Update(gomock.Any(), gomock.Any(), gomock.Any()).Return(int64(1), nil),
		blobs.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(nil, gorm.ErrRecordNotFound),
		blobs.EXPECT().Create(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, created *model.Blob, _ ...db.Option) error {
			created.ID = blob.ID
			return nil
		}),
		entries.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(&model.Entry{FolderID: 50, Name: "Projects", Kind: model.EntryKindDirectory}, nil),
		entries.EXPECT().CreateWithChange(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, created *model.Entry, change *model.EntryChange) error {
			if change.Kind != model.EntryChangeKindCreated || change.RelativePath != "Projects/notes.txt" {
				t.Fatalf("change = %#v", change)
			}
			created.ID = entry.ID
			return nil
		}),
		sessions.EXPECT().Update(gomock.Any(), gomock.Any(), gomock.Any()).Return(int64(0), errors.New("database unavailable")),
	)
	if _, err := service.CompleteUpload(context.Background(), 7, 99); err == nil {
		t.Fatal("expected session marker failure")
	}

	gomock.InOrder(
		sessions.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(session, nil),
		entries.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(entry, nil),
		blobs.EXPECT().FindOneByID(gomock.Any(), int64(11)).Return(blob, nil),
		sessions.EXPECT().Update(gomock.Any(), gomock.Any(), gomock.Any()).Return(int64(1), nil),
	)
	recovered, err := service.CompleteUpload(context.Background(), 7, 99)
	if err != nil {
		t.Fatalf("CompleteUpload() retry error = %v", err)
	}
	if recovered.ID != 22 || recovered.ContentHash != checksum {
		t.Fatalf("recovered entry = %#v", recovered)
	}
}

func TestCommitUploadEntryUpdatesExistingEntryWithUpdatedChange(t *testing.T) {
	controller := gomock.NewController(t)
	entries := drive.NewMockEntryDAO(controller)
	service := &Service{entries: entries}
	existing := &model.Entry{
		Model: db.Model{ID: 22}, OwnerID: 7, FolderID: 50, ParentID: 12,
		Name: "notes.txt", Kind: model.EntryKindFile, Revision: 2,
	}

	entries.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(
		&model.Entry{FolderID: 50, Name: "Projects", Kind: model.EntryKindDirectory}, nil,
	)
	entries.EXPECT().UpdateWithChange(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, filter *model.EntryFilter, update map[string]any, change *model.EntryChange) (int64, error) {
			if change.Kind != model.EntryChangeKindUpdated || change.RelativePath != "Projects/notes.txt" {
				t.Fatalf("change = %#v", change)
			}
			if update["revision"] != uint64(3) {
				t.Fatalf("update = %#v", update)
			}
			return int64(1), nil
		},
	)

	blob := &model.Blob{Model: db.Model{ID: 11}}
	updated, err := service.commitUploadEntry(context.Background(), model.PrepareUploadParams{
		OwnerID: 7, FolderID: 50, ParentID: 12, Name: "notes.txt",
		ExpectedEntryID: 22, ExpectedRevision: 2,
	}, existing, blob, storage.StoredObject{Size: 5, Checksum: checksumOf("notes")})
	if err != nil {
		t.Fatalf("commitUploadEntry() error = %v", err)
	}
	if updated.Revision != 3 || updated.BlobID != 11 {
		t.Fatalf("updated = %#v", updated)
	}
}

func TestPrepareUploadRejectsStaleRevisionBeforeCreatingSession(t *testing.T) {
	controller := gomock.NewController(t)
	entries := drive.NewMockEntryDAO(controller)
	folders := drive.NewMockFolderDAO(controller)
	sessions := drive.NewMockUploadSessionDAO(controller)
	service := &Service{entries: entries, folders: folders, uploadSessions: sessions}

	sessions.EXPECT().Find(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil, nil)
	folders.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(&model.Folder{}, nil)
	entries.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(&model.Entry{
		Model: db.Model{ID: 22}, OwnerID: 7, FolderID: 50, Name: "notes.txt",
		Kind: model.EntryKindFile, Revision: 4,
	}, nil)

	_, err := service.PrepareUpload(context.Background(), model.PrepareUploadParams{
		OwnerID: 7, FolderID: 50, Name: "notes.txt", ExpectedSize: 5,
		ExpectedChecksum: checksumOf("notes"), ExpectedEntryID: 22, ExpectedRevision: 3,
		ExpectedContentHash: checksumOf("previous"),
	})
	if !errors.Is(err, drive.ErrRevisionConflict) {
		t.Fatalf("PrepareUpload() error = %v", err)
	}
}

func TestAbortUploadDeletesOwnedTemporaryObject(t *testing.T) {
	controller := gomock.NewController(t)
	blobs := drive.NewMockBlobDAO(controller)
	sessions := drive.NewMockUploadSessionDAO(controller)
	objectStorage := &fakeStorage{}
	service := &Service{blobs: blobs, uploadSessions: sessions, storage: objectStorage}
	session := &model.UploadSession{
		Model: db.Model{ID: 99}, OwnerID: 7, Status: model.UploadStatusCompleting,
		StorageBackend: "local", TemporaryKey: "temporary-key", StorageCreated: true,
	}
	sessions.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(session, nil)
	blobs.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(nil, gorm.ErrRecordNotFound)
	sessions.EXPECT().Find(gomock.Any(), nil, gomock.Any()).Return(nil, nil)
	sessions.EXPECT().Update(gomock.Any(), gomock.Any(), gomock.Any()).Return(int64(1), nil)

	if err := service.AbortUpload(context.Background(), 7, 99); err != nil {
		t.Fatalf("AbortUpload() error = %v", err)
	}
	if objectStorage.deleted != "temporary-key" {
		t.Fatalf("deleted key = %q", objectStorage.deleted)
	}
}

func TestAbortUploadPreservesObjectReferencedByCompletedUpload(t *testing.T) {
	controller := gomock.NewController(t)
	blobs := drive.NewMockBlobDAO(controller)
	sessions := drive.NewMockUploadSessionDAO(controller)
	objectStorage := &fakeStorage{}
	service := &Service{blobs: blobs, uploadSessions: sessions, storage: objectStorage}
	session := &model.UploadSession{
		Model: db.Model{ID: 99}, OwnerID: 7, Status: model.UploadStatusCompleting,
		StorageBackend: "local", TemporaryKey: "shared-key", StorageCreated: true,
	}
	sessions.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(session, nil)
	blobs.EXPECT().FindOne(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, filter *model.BlobFilter, _ ...db.Option) (*model.Blob, error) {
		if len(filter.StorageBackend.Args) != 1 || filter.StorageBackend.Args[0] != "local" ||
			len(filter.StorageKey.Args) != 1 || filter.StorageKey.Args[0] != "shared-key" {
			t.Fatalf("blob filter = %#v", filter)
		}
		return &model.Blob{StorageBackend: "local", StorageKey: "shared-key", State: model.BlobStateReady}, nil
	})
	sessions.EXPECT().Update(gomock.Any(), gomock.Any(), gomock.Any()).Return(int64(1), nil)

	if err := service.AbortUpload(context.Background(), 7, 99); err != nil {
		t.Fatalf("AbortUpload() error = %v", err)
	}
	if objectStorage.deleted != "" {
		t.Fatalf("deleted referenced key = %q", objectStorage.deleted)
	}
}

func TestAbortUploadPreservesObjectReferencedByPendingUpload(t *testing.T) {
	controller := gomock.NewController(t)
	blobs := drive.NewMockBlobDAO(controller)
	sessions := drive.NewMockUploadSessionDAO(controller)
	objectStorage := &fakeStorage{}
	service := &Service{blobs: blobs, uploadSessions: sessions, storage: objectStorage}
	session := &model.UploadSession{
		Model: db.Model{ID: 99}, OwnerID: 7, Status: model.UploadStatusCompleting,
		StorageBackend: "local", TemporaryKey: "shared-key", StorageCreated: true,
		ChecksumAlgorithm: "sha256", ExpectedChecksum: checksumOf("shared"), ExpectedSize: 6,
	}
	pending := &model.UploadSession{
		Model: db.Model{ID: 100}, OwnerID: 8, Status: model.UploadStatusInitiated,
		StorageBackend: "local", ChecksumAlgorithm: "sha256", ExpectedChecksum: session.ExpectedChecksum,
		ExpectedSize: session.ExpectedSize,
	}
	sessions.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(session, nil)
	blobs.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(nil, gorm.ErrRecordNotFound)
	sessions.EXPECT().Find(gomock.Any(), nil, gomock.Any()).Return([]*model.UploadSession{pending}, nil)
	sessions.EXPECT().Update(gomock.Any(), gomock.Any(), gomock.Any()).Return(int64(1), nil)

	if err := service.AbortUpload(context.Background(), 7, 99); err != nil {
		t.Fatalf("AbortUpload() error = %v", err)
	}
	if objectStorage.deleted != "" {
		t.Fatalf("deleted object referenced by pending upload = %q", objectStorage.deleted)
	}
}

func TestCompleteUploadStopsWhenAbortClaimsSession(t *testing.T) {
	controller := gomock.NewController(t)
	blobs := drive.NewMockBlobDAO(controller)
	entries := drive.NewMockEntryDAO(controller)
	sessions := drive.NewMockUploadSessionDAO(controller)
	service := &Service{blobs: blobs, entries: entries, uploadSessions: sessions, storage: &fakeStorage{}}
	session := &model.UploadSession{
		Model: db.Model{ID: 99}, OwnerID: 7, FolderID: 50, Name: "notes.txt",
		ExpectedSize: 5, ReceivedSize: 5, ExpectedChecksum: checksumOf("notes"),
		TemporaryKey: "temporary-key", Status: model.UploadStatusCompleting,
		ExpiresAt: time.Now().Add(time.Hour),
	}
	aborted := *session
	aborted.Status = model.UploadStatusAborted

	gomock.InOrder(
		sessions.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(session, nil),
		entries.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(nil, gorm.ErrRecordNotFound),
		sessions.EXPECT().Update(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, filter *model.UploadSessionFilter, update map[string]any) (int64, error) {
				if len(filter.Status.Args) != 1 || filter.Status.Args[0] != model.UploadStatusCompleting ||
					update["status"] != model.UploadStatusCommitting {
					t.Fatalf("completion claim = filter %#v, update %#v", filter, update)
				}
				return 0, nil
			},
		),
		sessions.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(&aborted, nil),
	)

	if _, err := service.CompleteUpload(context.Background(), 7, 99); !errors.Is(err, drive.ErrUploadState) {
		t.Fatalf("CompleteUpload() error = %v, want upload state error", err)
	}
}

func TestAbortUploadStopsWhenCompleteClaimsSession(t *testing.T) {
	controller := gomock.NewController(t)
	sessions := drive.NewMockUploadSessionDAO(controller)
	objectStorage := &fakeStorage{}
	service := &Service{uploadSessions: sessions, storage: objectStorage}
	session := &model.UploadSession{
		Model: db.Model{ID: 99}, OwnerID: 7, Status: model.UploadStatusCompleting,
		StorageBackend: "local", TemporaryKey: "temporary-key", StorageCreated: true,
	}
	committing := *session
	committing.Status = model.UploadStatusCommitting

	gomock.InOrder(
		sessions.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(session, nil),
		sessions.EXPECT().Update(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, filter *model.UploadSessionFilter, update map[string]any) (int64, error) {
				if len(filter.Status.Args) != 1 || filter.Status.Args[0] != model.UploadStatusCompleting ||
					update["status"] != model.UploadStatusAborted {
					t.Fatalf("abort claim = filter %#v, update %#v", filter, update)
				}
				return 0, nil
			},
		),
		sessions.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(&committing, nil),
	)

	if err := service.AbortUpload(context.Background(), 7, 99); !errors.Is(err, drive.ErrUploadState) {
		t.Fatalf("AbortUpload() error = %v, want upload state error", err)
	}
	if objectStorage.deleted != "" {
		t.Fatalf("deleted object after losing completion race = %q", objectStorage.deleted)
	}
}

func TestUploadContentResumesFromStoredOffset(t *testing.T) {
	controller := gomock.NewController(t)
	blobs := drive.NewMockBlobDAO(controller)
	entries := drive.NewMockEntryDAO(controller)
	sessions := drive.NewMockUploadSessionDAO(controller)
	objectStorage := &fakeStorage{}
	service := &Service{blobs: blobs, entries: entries, uploadSessions: sessions, storage: objectStorage}
	content := "resumable upload"
	half := len(content) / 2
	checksum := checksumOf(content)
	session := &model.UploadSession{
		Model: db.Model{ID: 99}, OwnerID: 7, ExpectedSize: uint64(len(content)),
		ExpectedChecksum: checksum, Status: model.UploadStatusInitiated,
		ExpiresAt: time.Now().Add(time.Hour),
	}

	// The first attempt delivers only the first half before the request ends.
	sessions.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(session, nil)
	sessions.EXPECT().Update(gomock.Any(), gomock.Any(), gomock.Any()).Return(int64(1), nil)
	sessions.EXPECT().Update(gomock.Any(), gomock.Any(), gomock.Any()).Return(int64(1), nil)
	if err := service.UploadContent(context.Background(), 7, 99, 0, uint64(half-1), uint64(len(content)), int64(half), strings.NewReader(content[:half])); !errors.Is(err, drive.ErrUploadIncomplete) {
		t.Fatalf("first UploadContent() error = %v", err)
	}
	if got := string(objectStorage.partials["7/99"]); got != content[:half] {
		t.Fatalf("stored buffer after first attempt = %q", got)
	}

	// The resumed attempt starts at the stored offset and appends the rest.
	sessions.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(session, nil)
	sessions.EXPECT().Update(gomock.Any(), gomock.Any(), gomock.Any()).Return(int64(1), nil)
	blobs.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(nil, gorm.ErrRecordNotFound)
	blobs.EXPECT().Create(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, blob *model.Blob, _ ...db.Option) error {
		blob.ID = 10
		return nil
	})
	sessions.EXPECT().Update(gomock.Any(), gomock.Any(), gomock.Any()).Return(int64(1), nil)
	if err := service.UploadContent(context.Background(), 7, 99, uint64(half), uint64(len(content)-1), uint64(len(content)), int64(len(content))-int64(half), strings.NewReader(content[half:])); err != nil {
		t.Fatalf("resumed UploadContent() error = %v", err)
	}
	if objectStorage.contents != content {
		t.Fatalf("committed content = %q", objectStorage.contents)
	}
	if _, ok := objectStorage.partials["7/99"]; ok {
		t.Fatal("resumable buffer was not consumed after commit")
	}
}

func TestUploadContentCommitsCompleteBufferWithEmptyBody(t *testing.T) {
	controller := gomock.NewController(t)
	blobs := drive.NewMockBlobDAO(controller)
	entries := drive.NewMockEntryDAO(controller)
	sessions := drive.NewMockUploadSessionDAO(controller)
	objectStorage := &fakeStorage{partials: map[string][]byte{"7/99": []byte("notes")}}
	service := &Service{blobs: blobs, entries: entries, uploadSessions: sessions, storage: objectStorage}
	checksum := checksumOf("notes")
	session := &model.UploadSession{
		Model: db.Model{ID: 99}, OwnerID: 7, ExpectedSize: 5,
		ExpectedChecksum: checksum, Status: model.UploadStatusInitiated,
		ExpiresAt: time.Now().Add(time.Hour),
	}

	sessions.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(session, nil)
	sessions.EXPECT().Update(gomock.Any(), gomock.Any(), gomock.Any()).Return(int64(1), nil)
	blobs.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(nil, gorm.ErrRecordNotFound)
	blobs.EXPECT().Create(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, blob *model.Blob, _ ...db.Option) error {
		blob.ID = 10
		return nil
	})
	sessions.EXPECT().Update(gomock.Any(), gomock.Any(), gomock.Any()).Return(int64(1), nil)
	if err := service.UploadContent(context.Background(), 7, 99, 5, 0, 0, 0, strings.NewReader("")); err != nil {
		t.Fatalf("UploadContent() error = %v", err)
	}
	if objectStorage.contents != "notes" {
		t.Fatalf("committed content = %q", objectStorage.contents)
	}
}

func TestUploadContentRejectsOffsetAheadOfBuffer(t *testing.T) {
	controller := gomock.NewController(t)
	sessions := drive.NewMockUploadSessionDAO(controller)
	service := &Service{uploadSessions: sessions, storage: &fakeStorage{}}
	session := &model.UploadSession{
		Model: db.Model{ID: 99}, OwnerID: 7, ExpectedSize: 10,
		ExpectedChecksum: checksumOf("0123456789"), Status: model.UploadStatusInitiated,
		ExpiresAt: time.Now().Add(time.Hour),
	}
	sessions.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(session, nil)
	err := service.UploadContent(context.Background(), 7, 99, 5, 0, 0, 5, strings.NewReader("ignored"))
	if !errors.Is(err, drive.ErrUploadOffset) {
		t.Fatalf("UploadContent() error = %v", err)
	}
}

func TestResumableUploadSessionOrdersNewestFirst(t *testing.T) {
	var output bytes.Buffer
	conn, err := gorm.Open(mysql.New(mysql.Config{
		DSN:                       "gorm:gorm@tcp(localhost:9910)/gorm?charset=utf8&parseTime=True&loc=Local",
		SkipInitializeWithVersion: true,
	}), &gorm.Config{
		DryRun:               true,
		DisableAutomaticPing: true,
		Logger: logger.New(log.New(&output, "", 0), logger.Config{
			LogLevel: logger.Info,
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	service := &Service{
		uploadSessions: db.NewBaseDAO[model.UploadSession, model.UploadSessionFilter](conn),
	}
	_, ok, err := service.resumableUploadSession(context.Background(), model.PrepareUploadParams{
		OwnerID: 7, FolderID: 50, ParentID: 12, Name: "notes.txt", ExpectedSize: 5,
		ExpectedChecksum: checksumOf("notes"),
	})
	if err != nil {
		t.Fatalf("resumableUploadSession() error = %v", err)
	}
	if ok {
		t.Fatal("dry-run query unexpectedly returned a session")
	}
	if query := output.String(); !strings.Contains(query, "ORDER BY `id` DESC") {
		t.Fatalf("query log = %q, want descending id order", query)
	}
}

func TestPrepareUploadResumesMatchingSession(t *testing.T) {
	controller := gomock.NewController(t)
	entries := drive.NewMockEntryDAO(controller)
	sessions := drive.NewMockUploadSessionDAO(controller)
	objectStorage := &fakeStorage{partials: map[string][]byte{"7/99": []byte("notes")}}
	service := &Service{entries: entries, uploadSessions: sessions, storage: objectStorage}
	checksum := checksumOf("notes")
	session := &model.UploadSession{
		Model: db.Model{ID: 99}, OwnerID: 7, FolderID: 50, ParentID: 12, Name: "notes.txt",
		ExpectedSize: 5, ExpectedChecksum: checksum, Status: model.UploadStatusInitiated,
		ExpiresAt: time.Now().Add(time.Hour),
	}
	sessions.EXPECT().Find(gomock.Any(), gomock.Any(), gomock.Any()).Return([]*model.UploadSession{session}, nil)
	entries.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(nil, gorm.ErrRecordNotFound)

	resumed, err := service.PrepareUpload(context.Background(), model.PrepareUploadParams{
		OwnerID: 7, FolderID: 50, ParentID: 12, Name: "notes.txt", ExpectedSize: 5, ExpectedChecksum: checksum,
	})
	if err != nil {
		t.Fatalf("PrepareUpload() error = %v", err)
	}
	if resumed.ID != 99 || resumed.ReceivedSize != 5 {
		t.Fatalf("resumed session = %#v", resumed)
	}
}

func TestPrepareUploadResumesSessionStoredAtMillisecondPrecision(t *testing.T) {
	controller := gomock.NewController(t)
	entries := drive.NewMockEntryDAO(controller)
	folders := drive.NewMockFolderDAO(controller)
	sessions := drive.NewMockUploadSessionDAO(controller)
	objectStorage := &fakeStorage{partials: map[string][]byte{"7/99": []byte("notes")}}
	service := &Service{entries: entries, folders: folders, uploadSessions: sessions, storage: objectStorage}
	checksum := checksumOf("notes")
	modifiedAt := time.Date(2026, 12, 14, 8, 46, 46, 123456789, time.UTC)
	session := &model.UploadSession{
		Model: db.Model{ID: 99}, OwnerID: 7, FolderID: 50, ParentID: 12, Name: "notes.txt",
		ExpectedSize: 5, ExpectedChecksum: checksum, Status: model.UploadStatusInitiated,
		ExpiresAt: time.Now().Add(time.Hour),
		// MySQL stores client_updated_at as datetime(3), so the value read back
		// is the client timestamp rounded to milliseconds.
		ClientUpdatedAt: sql.NullTime{Time: modifiedAt.Truncate(time.Millisecond), Valid: true},
	}
	sessions.EXPECT().Find(gomock.Any(), gomock.Any(), gomock.Any()).Return([]*model.UploadSession{session}, nil)
	folders.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(&model.Folder{ID: 50}, nil).AnyTimes()
	entries.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(nil, gorm.ErrRecordNotFound).AnyTimes()
	sessions.EXPECT().Create(gomock.Any(), gomock.Any()).Times(0)

	resumed, err := service.PrepareUpload(context.Background(), model.PrepareUploadParams{
		OwnerID: 7, FolderID: 50, ParentID: 12, Name: "notes.txt", ExpectedSize: 5, ExpectedChecksum: checksum,
		ClientUpdatedAt: modifiedAt,
	})
	if err != nil {
		t.Fatalf("PrepareUpload() error = %v", err)
	}
	if resumed.ID != 99 || resumed.ReceivedSize != 5 {
		t.Fatalf("resumed session = %#v", resumed)
	}
}

func TestAbortUploadDeletesResumableBuffer(t *testing.T) {
	controller := gomock.NewController(t)
	sessions := drive.NewMockUploadSessionDAO(controller)
	objectStorage := &fakeStorage{partials: map[string][]byte{"7/99": []byte("notes")}}
	service := &Service{uploadSessions: sessions, storage: objectStorage}
	session := &model.UploadSession{
		Model: db.Model{ID: 99}, OwnerID: 7, ExpectedSize: 5,
		ExpectedChecksum: checksumOf("notes"), Status: model.UploadStatusInitiated,
		ExpiresAt: time.Now().Add(time.Hour),
	}
	sessions.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(session, nil)
	sessions.EXPECT().Update(gomock.Any(), gomock.Any(), gomock.Any()).Return(int64(1), nil)
	if err := service.AbortUpload(context.Background(), 7, 99); err != nil {
		t.Fatalf("AbortUpload() error = %v", err)
	}
	if _, ok := objectStorage.partials["7/99"]; ok {
		t.Fatal("resumable buffer still present after abort")
	}
	if len(objectStorage.deletedPartials) != 1 || objectStorage.deletedPartials[0] != "7/99" {
		t.Fatalf("deleted partials = %#v", objectStorage.deletedPartials)
	}
}

func TestUploadContentRangeRejectsTotalSizeMismatch(t *testing.T) {
	controller := gomock.NewController(t)
	sessions := drive.NewMockUploadSessionDAO(controller)
	service := &Service{uploadSessions: sessions}
	sessions.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(&model.UploadSession{
		Model:        db.Model{ID: 99},
		OwnerID:      7,
		ExpectedSize: 5,
		Status:       model.UploadStatusInitiated,
		ExpiresAt:    time.Now().Add(time.Hour),
	}, nil)

	err := service.UploadContent(context.Background(), 7, 99, 0, 4, 6, 5, strings.NewReader("notes"))
	if !errors.Is(err, drive.ErrInvalidUpload) {
		t.Fatalf("UploadContent() error = %v", err)
	}
}

func TestUploadContentExpiresSessionAndDropsBuffer(t *testing.T) {
	controller := gomock.NewController(t)
	sessions := drive.NewMockUploadSessionDAO(controller)
	objectStorage := &fakeStorage{partials: map[string][]byte{"7/99": []byte("no")}}
	service := &Service{uploadSessions: sessions, storage: objectStorage}
	session := &model.UploadSession{
		Model: db.Model{ID: 99}, OwnerID: 7, ExpectedSize: 5,
		ExpectedChecksum: checksumOf("notes"), Status: model.UploadStatusInitiated,
		ExpiresAt: time.Now().Add(-time.Minute),
	}
	sessions.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(session, nil)
	sessions.EXPECT().Update(gomock.Any(), gomock.Any(), gomock.Any()).Return(int64(1), nil)
	err := service.UploadContent(context.Background(), 7, 99, 0, 0, 0, int64(len("notes")), strings.NewReader("notes"))
	if !errors.Is(err, drive.ErrUploadExpired) {
		t.Fatalf("UploadContent() error = %v", err)
	}
	if _, ok := objectStorage.partials["7/99"]; ok {
		t.Fatal("expired upload kept its resumable buffer")
	}
}

type fakeStorage struct {
	contents        string
	deleted         string
	partials        map[string][]byte
	deletedPartials []string
}

func (s *fakeStorage) Put(_ context.Context, content io.Reader) (storage.StoredObject, error) {
	data, err := io.ReadAll(content)
	if err != nil {
		return storage.StoredObject{}, err
	}
	s.contents = string(data)
	checksum := checksumOf(s.contents)
	return storage.StoredObject{Key: checksum, ETag: checksum, Checksum: checksum, Size: uint64(len(data)), Created: true}, nil
}

func (s *fakeStorage) Delete(_ context.Context, key string) error {
	s.deleted = key
	return nil
}

func (s *fakeStorage) PartialSize(_ context.Context, key string) (uint64, error) {
	return uint64(len(s.partials[key])), nil
}

func (s *fakeStorage) OpenPartial(_ context.Context, key string, offset uint64) (storage.PartialWriter, error) {
	if s.partials == nil {
		s.partials = make(map[string][]byte)
	}
	data := append([]byte(nil), s.partials[key]...)
	if offset > uint64(len(data)) {
		return nil, storage.ErrPartialOffset
	}
	s.partials[key] = data[:offset]
	return &fakePartialWriter{storage: s, key: key}, nil
}

func (s *fakeStorage) CommitPartial(_ context.Context, key string) (storage.StoredObject, error) {
	data, ok := s.partials[key]
	if !ok {
		return storage.StoredObject{}, storage.ErrPartialNotFound
	}
	delete(s.partials, key)
	s.contents = string(data)
	checksum := checksumOf(s.contents)
	return storage.StoredObject{Key: checksum, ETag: checksum, Checksum: checksum, Size: uint64(len(data)), Created: true}, nil
}

func (s *fakeStorage) DeletePartial(_ context.Context, key string) error {
	delete(s.partials, key)
	s.deletedPartials = append(s.deletedPartials, key)
	return nil
}

type fakePartialWriter struct {
	storage *fakeStorage
	key     string
}

func (w *fakePartialWriter) Write(p []byte) (int, error) {
	w.storage.partials[w.key] = append(w.storage.partials[w.key], p...)
	return len(p), nil
}

func (w *fakePartialWriter) Close() error { return nil }

func checksumOf(content string) string {
	checksum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(checksum[:])
}
