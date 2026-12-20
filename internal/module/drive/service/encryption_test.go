package service

import (
	"bytes"
	"errors"
	"github.com/golang/mock/gomock"
	"github.com/syncnest-io/syncnest-server/internal/module/drive"
	"github.com/syncnest-io/syncnest-server/internal/module/drive/model"
	"strings"
	"testing"
)

func TestEncryptedRootRejectsLegacyMutations(t *testing.T) {
	ctrl := gomock.NewController(t)
	folders := drive.NewMockFolderDAO(ctrl)
	sessions := drive.NewMockUploadSessionDAO(ctrl)
	s := &Service{folders: folders, uploadSessions: sessions}
	root := &model.Folder{KeyEnvelope: bytes.Repeat([]byte{1}, 145), Revision: 1}
	folders.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(root, nil).Times(6)
	ctx := t.Context()
	if _, err := s.RenameFolder(ctx, 7, 1, "plain", 1); !errors.Is(err, drive.ErrInvalidFolder) {
		t.Fatal(err)
	}
	if err := s.DeleteFolder(ctx, 7, 1, 1); !errors.Is(err, drive.ErrInvalidFolder) {
		t.Fatal(err)
	}
	if _, err := s.AddDirectory(ctx, model.AddDirectoryParams{OwnerID: 7, FolderID: 1, Name: "plain"}); !errors.Is(err, drive.ErrInvalidFolder) {
		t.Fatal(err)
	}
	if err := s.DeleteEntry(ctx, 7, 1, 2, 1); !errors.Is(err, drive.ErrInvalidFolder) {
		t.Fatal(err)
	}
	if _, err := s.MoveEntry(ctx, model.MoveEntryParams{OwnerID: 7, FolderID: 1, EntryID: 2, Name: "plain", ExpectedRevision: 1}); !errors.Is(err, drive.ErrInvalidFolder) {
		t.Fatal(err)
	}
	data := bytes.Repeat([]byte{1}, 128)
	sessions.EXPECT().Find(gomock.Any(), gomock.Any(), gomock.Any()).Return([]*model.UploadSession{{EncryptedMetadata: data, Status: model.UploadStatusCompleting}}, nil)
	params := model.PrepareUploadParams{OwnerID: 7, FolderID: 1, Name: "sn1_" + strings.Repeat("A", 32), ExpectedChecksum: strings.Repeat("a", 64), ExpectedSize: 32, MediaType: "application/octet-stream"}
	if _, err := s.PrepareUpload(ctx, params); !errors.Is(err, drive.ErrInvalidUpload) {
		t.Fatal(err)
	}
	params.EncryptedMetadata = data
	if !validUploadMode(model.WithEncryptionVersion(ctx, 1), root, params) || validUploadMode(ctx, root, params) {
		t.Fatal("incorrect mode")
	}
}
