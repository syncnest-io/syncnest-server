package storage

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocalPutDeduplicatesContent(t *testing.T) {
	root := t.TempDir()
	storage, err := NewLocal(root)
	if err != nil {
		t.Fatal(err)
	}

	first, err := storage.Put(context.Background(), strings.NewReader("syncnest"))
	if err != nil {
		t.Fatalf("first Put() error = %v", err)
	}
	second, err := storage.Put(context.Background(), strings.NewReader("syncnest"))
	if err != nil {
		t.Fatalf("second Put() error = %v", err)
	}
	if !first.Created || second.Created {
		t.Fatalf("Created = %v, %v", first.Created, second.Created)
	}
	if first.Key != second.Key || first.Checksum != second.Checksum || first.Size != 8 {
		t.Fatalf("objects = %#v, %#v", first, second)
	}
	contents, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(first.Key)))
	if err != nil || string(contents) != "syncnest" {
		t.Fatalf("stored contents = %q, %v", contents, err)
	}
}

func TestLocalDeleteRejectsEscapingKey(t *testing.T) {
	storage, err := NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := storage.Delete(context.Background(), "../outside"); err == nil {
		t.Fatal("Delete() error = nil")
	}
}
