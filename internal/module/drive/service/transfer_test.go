package service

import (
	"context"
	"testing"

	"github.com/golang/mock/gomock"

	"github.com/syncnest-io/syncnest-server/internal/module/drive"
	"github.com/syncnest-io/syncnest-server/internal/module/drive/model"
	"github.com/syncnest-io/syncnest-server/pkg/db"
)

func TestListUploadSessionsReturnsValueCopies(t *testing.T) {
	controller := gomock.NewController(t)
	sessions := drive.NewMockUploadSessionDAO(controller)
	stored := &model.UploadSession{
		Model: db.Model{ID: 42},
		Name:  "archive.zip",
	}
	sessions.EXPECT().Find(gomock.Any(), nil, gomock.Any(), gomock.Any()).Return([]*model.UploadSession{stored, nil}, nil)

	result, err := (&Service{uploadSessions: sessions}).ListUploadSessions(context.Background(), 250)
	if err != nil {
		t.Fatalf("ListUploadSessions() error = %v", err)
	}
	if len(result) != 1 || result[0].ID != 42 {
		t.Fatalf("ListUploadSessions() = %#v", result)
	}
	result[0].Name = "changed.zip"
	if stored.Name != "archive.zip" {
		t.Fatal("ListUploadSessions() returned a reference to DAO-owned data")
	}
}
