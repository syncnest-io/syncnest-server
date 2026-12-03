package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/golang/mock/gomock"
	"gorm.io/gorm"

	"github.com/syncnest-io/syncnest-server/internal/module/drive"
	"github.com/syncnest-io/syncnest-server/internal/module/drive/model"
	"github.com/syncnest-io/syncnest-server/pkg/db"
	"github.com/syncnest-io/syncnest-server/pkg/storage"
)

func TestUploadFileCreatesBlobAndEntry(t *testing.T) {
	controller := gomock.NewController(t)
	blobs := drive.NewMockBlobDAO(controller)
	entries := drive.NewMockEntryDAO(controller)
	folders := drive.NewMockFolderDAO(controller)
	storage := &fakeStorage{}
	service := &Service{blobs: blobs, entries: entries, folders: folders, storage: storage}
	content := "syncnest upload"
	checksum := checksumOf(content)
	modifiedAt := time.Date(2026, 12, 2, 10, 0, 0, 123, time.UTC)

	folders.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(&model.Folder{}, nil)
	gomock.InOrder(
		entries.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(&model.Entry{FolderID: 50, Kind: model.EntryKindDirectory}, nil),
		entries.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(nil, gorm.ErrRecordNotFound),
	)
	blobs.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(nil, gorm.ErrRecordNotFound)
	blobs.EXPECT().Create(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, blob *model.Blob, _ ...any) error {
		blob.ID = 11
		return nil
	})
	entries.EXPECT().Create(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, entry *model.Entry, _ ...any) error {
		if entry.FolderID != 50 {
			t.Fatalf("folder ID = %d, want 50", entry.FolderID)
		}
		entry.ID = 22
		return nil
	})

	entry, err := service.UploadFile(context.Background(), model.UploadFileParams{
		OwnerID:          7,
		FolderID:         50,
		ParentID:         12,
		Name:             "notes.txt",
		MediaType:        "text/plain",
		ExpectedSize:     uint64(len(content)),
		ExpectedChecksum: checksum,
		ClientUpdatedAt:  modifiedAt,
		Content:          strings.NewReader(content),
	})
	if err != nil {
		t.Fatalf("UploadFile() error = %v", err)
	}
	if entry.ID != 22 || entry.OwnerID != 7 || entry.FolderID != 50 || entry.BlobID != 11 || entry.Name != "notes.txt" || entry.Size != uint64(len(content)) {
		t.Fatalf("entry = %#v", entry)
	}
	if !entry.ClientUpdatedAt.Valid || !entry.ClientUpdatedAt.Time.Equal(modifiedAt) {
		t.Fatalf("ClientUpdatedAt = %#v", entry.ClientUpdatedAt)
	}
	if storage.contents != content || storage.deleted != "" {
		t.Fatalf("storage = %#v", storage)
	}
}

func TestUploadFileRejectsChecksumMismatchAndDeletesNewObject(t *testing.T) {
	controller := gomock.NewController(t)
	entries := drive.NewMockEntryDAO(controller)
	folders := drive.NewMockFolderDAO(controller)
	storage := &fakeStorage{}
	service := &Service{entries: entries, folders: folders, storage: storage}
	folders.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(&model.Folder{}, nil)
	entries.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(nil, gorm.ErrRecordNotFound)

	_, err := service.UploadFile(context.Background(), model.UploadFileParams{
		OwnerID:          7,
		FolderID:         50,
		Name:             "notes.txt",
		ExpectedSize:     5,
		ExpectedChecksum: checksumOf("other"),
		Content:          strings.NewReader("notes"),
	})
	if !errors.Is(err, drive.ErrChecksumMismatch) {
		t.Fatalf("UploadFile() error = %v", err)
	}
	if storage.deleted == "" {
		t.Fatal("new object was not deleted")
	}
}

func TestUploadFileUpdatesMatchingRevision(t *testing.T) {
	controller := gomock.NewController(t)
	blobs := drive.NewMockBlobDAO(controller)
	entries := drive.NewMockEntryDAO(controller)
	folders := drive.NewMockFolderDAO(controller)
	storage := &fakeStorage{}
	service := &Service{blobs: blobs, entries: entries, folders: folders, storage: storage}
	content := "updated content"
	checksum := checksumOf(content)
	previousChecksum := checksumOf("previous content")
	existing := &model.Entry{
		Model: db.Model{ID: 22}, OwnerID: 7, FolderID: 50, Name: "notes.txt",
		Kind: model.EntryKindFile, BlobID: 8, Revision: 3,
	}

	folders.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(&model.Folder{}, nil)
	entries.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(existing, nil)
	blobs.EXPECT().FindOneByID(gomock.Any(), int64(8)).Return(&model.Blob{Checksum: previousChecksum}, nil)
	blobs.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(nil, gorm.ErrRecordNotFound)
	blobs.EXPECT().Create(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, blob *model.Blob, _ ...any) error {
		blob.ID = 11
		return nil
	})
	entries.EXPECT().Update(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, filter *model.EntryFilter, update map[string]any) (int64, error) {
			if filter.Revision.GetArgs()[0] != uint64(3) || update["revision"] != uint64(4) {
				t.Fatalf("filter = %#v, update = %#v", filter, update)
			}
			return 1, nil
		},
	)

	entry, err := service.UploadFile(context.Background(), model.UploadFileParams{
		OwnerID: 7, FolderID: 50, Name: "notes.txt", ExpectedSize: uint64(len(content)),
		ExpectedChecksum: checksum, ExpectedEntryID: 22, ExpectedRevision: 3, ExpectedContentHash: previousChecksum,
		Content: strings.NewReader(content),
	})
	if err != nil {
		t.Fatalf("UploadFile() error = %v", err)
	}
	if entry.Revision != 4 || entry.BlobID != 11 || entry.ContentHash != checksum {
		t.Fatalf("entry = %#v", entry)
	}
}

func TestUploadFileRejectsStaleRevisionBeforeStoringContent(t *testing.T) {
	controller := gomock.NewController(t)
	entries := drive.NewMockEntryDAO(controller)
	folders := drive.NewMockFolderDAO(controller)
	storage := &fakeStorage{}
	service := &Service{entries: entries, folders: folders, storage: storage}

	folders.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(&model.Folder{}, nil)
	entries.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(&model.Entry{
		Model: db.Model{ID: 22}, OwnerID: 7, FolderID: 50, Name: "notes.txt",
		Kind: model.EntryKindFile, Revision: 4,
	}, nil)

	_, err := service.UploadFile(context.Background(), model.UploadFileParams{
		OwnerID: 7, FolderID: 50, Name: "notes.txt", ExpectedSize: 5,
		ExpectedChecksum: checksumOf("notes"), ExpectedEntryID: 22, ExpectedRevision: 3, ExpectedContentHash: checksumOf("previous"),
		Content: strings.NewReader("notes"),
	})
	if !errors.Is(err, drive.ErrRevisionConflict) {
		t.Fatalf("UploadFile() error = %v", err)
	}
	if storage.contents != "" {
		t.Fatalf("stale upload wrote content %q", storage.contents)
	}
}

func TestUploadFileRejectsChangedContentAtSameRevision(t *testing.T) {
	controller := gomock.NewController(t)
	blobs := drive.NewMockBlobDAO(controller)
	entries := drive.NewMockEntryDAO(controller)
	folders := drive.NewMockFolderDAO(controller)
	storage := &fakeStorage{}
	service := &Service{blobs: blobs, entries: entries, folders: folders, storage: storage}

	folders.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(&model.Folder{}, nil)
	entries.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(&model.Entry{
		Model: db.Model{ID: 22}, OwnerID: 7, FolderID: 50, Name: "notes.txt",
		Kind: model.EntryKindFile, BlobID: 8, Revision: 3,
	}, nil)
	blobs.EXPECT().FindOneByID(gomock.Any(), int64(8)).Return(&model.Blob{Checksum: checksumOf("changed remotely")}, nil)

	_, err := service.UploadFile(context.Background(), model.UploadFileParams{
		OwnerID: 7, FolderID: 50, Name: "notes.txt", ExpectedSize: 5,
		ExpectedChecksum: checksumOf("notes"), ExpectedEntryID: 22, ExpectedRevision: 3,
		ExpectedContentHash: checksumOf("previous"), Content: strings.NewReader("notes"),
	})
	if !errors.Is(err, drive.ErrRevisionConflict) {
		t.Fatalf("UploadFile() error = %v", err)
	}
	if storage.contents != "" {
		t.Fatalf("conflicting upload wrote content %q", storage.contents)
	}
}

type fakeStorage struct {
	contents string
	deleted  string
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

func checksumOf(content string) string {
	checksum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(checksum[:])
}
