package config

import (
	"context"
	"strings"
	"testing"

	"github.com/samber/do/v2"

	"github.com/syncnest-io/syncnest-server/pkg/storage"
)

func TestObjectStorageRegistration(t *testing.T) {
	injector := do.New()
	Config{Storage: Storage{Path: t.TempDir()}}.Init(injector)

	objectStorage, err := do.Invoke[storage.ObjectStorage](injector)
	if err != nil {
		t.Fatalf("Invoke() error = %v", err)
	}
	stored, err := objectStorage.Put(context.Background(), strings.NewReader("syncnest"))
	if err != nil {
		t.Fatalf("Put() error = %v", err)
	}
	if stored.Size != 8 {
		t.Fatalf("Size = %d, want 8", stored.Size)
	}
}
