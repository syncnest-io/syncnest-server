package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"strings"
	"testing"

	"github.com/golang/mock/gomock"
	"gorm.io/gorm"

	"github.com/syncnest-io/syncnest-server/internal/module/drive"
	"github.com/syncnest-io/syncnest-server/internal/module/drive/model"
	"github.com/syncnest-io/syncnest-server/pkg/db"
	"github.com/syncnest-io/syncnest-server/pkg/storage"
)

func TestPutBlobVariantStoresThumbnailBlobAndRelation(t *testing.T) {
	controller := gomock.NewController(t)
	blobs := drive.NewMockBlobDAO(controller)
	variants := drive.NewMockBlobVariantDAO(controller)
	entries := drive.NewMockEntryDAO(controller)
	objectStorage := newVariantStorage()
	service := &Service{blobs: blobs, blobVariants: variants, entries: entries, storage: objectStorage}
	content := testVariantPNG(t, 2, 1)
	digest := sha256.Sum256(content)
	checksum := hex.EncodeToString(digest[:])

	entries.EXPECT().FindOne(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, filter *model.EntryFilter, _ ...db.Option) (*model.Entry, error) {
			if filter.ID.Args[0] != int64(22) || filter.OwnerID.Args[0] != int64(7) || filter.Revision.Args[0] != uint64(3) {
				t.Fatalf("entry filter = %#v", filter)
			}
			return &model.Entry{Model: db.Model{ID: 22}, OwnerID: 7, BlobID: 11, Kind: model.EntryKindFile, Revision: 3}, nil
		},
	)
	variants.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(nil, gorm.ErrRecordNotFound)
	blobs.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(nil, gorm.ErrRecordNotFound)
	blobs.EXPECT().Create(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, blob *model.Blob, _ ...db.Option) error {
			blob.ID = 44
			return nil
		},
	)
	variants.EXPECT().Create(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, variant *model.BlobVariant, _ ...db.Option) error {
			if variant.SourceBlobID != 11 || variant.BlobID != 44 || variant.Variant != gridBlobVariant ||
				variant.MediaType != "image/png" || variant.Width != 2 || variant.Height != 1 {
				t.Fatalf("variant = %#v", variant)
			}
			variant.ID = 55
			return nil
		},
	)

	variant, err := service.PutBlobVariant(context.Background(), 7, model.PutBlobVariantParams{
		EntryID: 22, EntryRevision: 3, Variant: gridBlobVariant,
		Content: content, ContentHash: strings.ToUpper(checksum), MediaType: "image/png", Width: 2, Height: 1,
	})
	if err != nil {
		t.Fatalf("PutBlobVariant() error = %v", err)
	}
	if variant.ID != 55 || variant.BlobID != 44 || !bytes.Equal(objectStorage.objects[checksum], content) {
		t.Fatalf("stored variant = %#v, objects = %#v", variant, objectStorage.objects)
	}
}

func TestPutBlobVariantRejectsWrongOwnerOrRevision(t *testing.T) {
	controller := gomock.NewController(t)
	entries := drive.NewMockEntryDAO(controller)
	content := testVariantPNG(t, 1, 1)
	digest := sha256.Sum256(content)
	entries.EXPECT().FindOne(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, filter *model.EntryFilter, _ ...db.Option) (*model.Entry, error) {
			if filter.OwnerID.Args[0] != int64(9) || filter.Revision.Args[0] != uint64(8) {
				t.Fatalf("entry filter = %#v", filter)
			}
			return nil, gorm.ErrRecordNotFound
		},
	)
	service := &Service{entries: entries}
	_, err := service.PutBlobVariant(context.Background(), 9, model.PutBlobVariantParams{
		EntryID: 22, EntryRevision: 8, Variant: gridBlobVariant, Content: content,
		ContentHash: hex.EncodeToString(digest[:]), MediaType: "image/png", Width: 1, Height: 1,
	})
	if !errors.Is(err, drive.ErrEntryNotFound) {
		t.Fatalf("PutBlobVariant() error = %v", err)
	}
}

func TestValidateBlobVariantRejectsInvalidMetadata(t *testing.T) {
	content := testVariantPNG(t, 2, 1)
	digest := sha256.Sum256(content)
	valid := model.PutBlobVariantParams{
		EntryID: 22, EntryRevision: 3, Variant: gridBlobVariant, Content: content,
		ContentHash: hex.EncodeToString(digest[:]), MediaType: "image/png", Width: 2, Height: 1,
	}
	tests := map[string]func(*model.PutBlobVariantParams){
		"hash":       func(params *model.PutBlobVariantParams) { params.ContentHash = strings.Repeat("0", 64) },
		"media type": func(params *model.PutBlobVariantParams) { params.MediaType = "image/jpeg" },
		"dimensions": func(params *model.PutBlobVariantParams) { params.Width = 3 },
	}
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			params := valid
			mutate(&params)
			if err := validateBlobVariant(params); err == nil {
				t.Fatal("validateBlobVariant() succeeded")
			}
		})
	}
}

func TestGetBlobVariantReadsThumbnailObjectOnly(t *testing.T) {
	controller := gomock.NewController(t)
	blobs := drive.NewMockBlobDAO(controller)
	variants := drive.NewMockBlobVariantDAO(controller)
	entries := drive.NewMockEntryDAO(controller)
	folders := drive.NewMockFolderDAO(controller)
	content := testVariantPNG(t, 2, 1)
	objectStorage := newVariantStorage()
	objectStorage.objects["thumbnail-key"] = content
	service := &Service{
		blobs: blobs, blobVariants: variants, entries: entries, folders: folders, storage: objectStorage,
	}

	folders.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(&model.Folder{Model: db.Model{ID: 30}, OwnerID: 7}, nil)
	entries.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(&model.Entry{
		Model: db.Model{ID: 22}, OwnerID: 7, FolderID: 30, Kind: model.EntryKindFile, BlobID: 11, Revision: 3,
	}, nil)
	blobs.EXPECT().FindOneByID(gomock.Any(), int64(11)).Return(&model.Blob{
		Model: db.Model{ID: 11}, State: model.BlobStateReady, StorageKey: "source-key", Size: 50,
	}, nil)
	variants.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(&model.BlobVariant{
		SourceBlobID: 11, BlobID: 44, Variant: gridBlobVariant, State: model.BlobVariantStateReady,
		MediaType: "image/png", Width: 2, Height: 1,
	}, nil)
	blobs.EXPECT().FindOneByID(gomock.Any(), int64(44)).Return(&model.Blob{
		Model: db.Model{ID: 44}, State: model.BlobStateReady, StorageKey: "thumbnail-key", Size: uint64(len(content)),
	}, nil)

	variant, err := service.GetBlobVariant(context.Background(), 7, 30, "cover.png", gridBlobVariant)
	if err != nil {
		t.Fatalf("GetBlobVariant() error = %v", err)
	}
	if !bytes.Equal(variant.Content, content) || len(objectStorage.opened) != 1 || objectStorage.opened[0] != "thumbnail-key" {
		t.Fatalf("variant = %#v, opened = %#v", variant, objectStorage.opened)
	}
}

type variantStorage struct {
	objects map[string][]byte
	opened  []string
}

func newVariantStorage() *variantStorage {
	return &variantStorage{objects: make(map[string][]byte)}
}

func (s *variantStorage) Put(_ context.Context, content io.Reader) (storage.StoredObject, error) {
	data, err := io.ReadAll(content)
	if err != nil {
		return storage.StoredObject{}, err
	}
	digest := sha256.Sum256(data)
	checksum := hex.EncodeToString(digest[:])
	s.objects[checksum] = append([]byte(nil), data...)
	return storage.StoredObject{
		Key: checksum, ETag: checksum, Checksum: checksum, Size: uint64(len(data)), Created: true,
	}, nil
}

func (s *variantStorage) Delete(_ context.Context, key string) error {
	delete(s.objects, key)
	return nil
}

func (s *variantStorage) PartialSize(context.Context, string) (uint64, error) {
	return 0, nil
}

func (s *variantStorage) OpenPartial(context.Context, string, uint64) (storage.PartialWriter, error) {
	return nil, storage.ErrPartialNotFound
}

func (s *variantStorage) CommitPartial(context.Context, string) (storage.StoredObject, error) {
	return storage.StoredObject{}, storage.ErrPartialNotFound
}

func (s *variantStorage) DeletePartial(context.Context, string) error {
	return nil
}

func (s *variantStorage) Open(_ context.Context, key string) (storage.ReadSeekCloser, error) {
	content, ok := s.objects[key]
	if !ok {
		return nil, errors.New("object not found")
	}
	s.opened = append(s.opened, key)
	return &variantReadSeekCloser{Reader: bytes.NewReader(content)}, nil
}

type variantReadSeekCloser struct {
	*bytes.Reader
}

func (*variantReadSeekCloser) Close() error { return nil }

func testVariantPNG(t *testing.T, width, height int) []byte {
	t.Helper()
	value := image.NewNRGBA(image.Rect(0, 0, width, height))
	value.Set(0, 0, color.NRGBA{R: 20, G: 80, B: 140, A: 255})
	var result bytes.Buffer
	if err := png.Encode(&result, value); err != nil {
		t.Fatal(err)
	}
	return result.Bytes()
}
