package model

import (
	"sync"
	"testing"

	"gorm.io/gorm/schema"
)

func TestDriveModelSchema(t *testing.T) {
	tests := []struct {
		model       any
		table       string
		uniqueIndex string
	}{
		{model: &Entry{}, table: "drive_entries", uniqueIndex: "uk_drive_entries_name"},
		{model: &Blob{}, table: "drive_blobs", uniqueIndex: "uk_drive_blobs_digest"},
		{model: &UploadSession{}, table: "drive_upload_sessions"},
		{model: &UploadPart{}, table: "drive_upload_parts", uniqueIndex: "uk_drive_upload_parts_number"},
	}

	for _, test := range tests {
		t.Run(test.table, func(t *testing.T) {
			parsed, err := schema.Parse(test.model, &sync.Map{}, schema.NamingStrategy{})
			if err != nil {
				t.Fatal(err)
			}
			if parsed.Table != test.table {
				t.Fatalf("table = %q, want %q", parsed.Table, test.table)
			}
			if test.uniqueIndex != "" {
				index := parsed.LookIndex(test.uniqueIndex)
				if index == nil || index.Class != "UNIQUE" {
					t.Fatalf("unique index %q is missing", test.uniqueIndex)
				}
			}
		})
	}
}
