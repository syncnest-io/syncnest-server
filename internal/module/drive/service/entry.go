package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/syncnest-io/syncnest-server/internal/module/drive"
	"github.com/syncnest-io/syncnest-server/internal/module/drive/model"
	"github.com/syncnest-io/syncnest-server/pkg/db"
)

func validateEntryName(name, kind string, invalidErr error) error {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\\`) || strings.ContainsRune(name, 0) {
		return fmt.Errorf("%w: invalid %s name", invalidErr, kind)
	}
	if len([]rune(name)) > 255 {
		return fmt.Errorf("%w: %s name is too long", invalidErr, kind)
	}
	return nil
}

func (s *Service) validateParent(ctx context.Context, ownerID, parentID int64, invalidErr error) (*model.Entry, error) {
	if parentID == 0 {
		return nil, nil
	}
	parent, err := s.entries.FindOne(ctx, &model.EntryFilter{
		ID:      db.Eq(parentID),
		OwnerID: db.Eq(ownerID),
	})
	if db.IsRecordNotFound(err) {
		return nil, fmt.Errorf("%w: parent directory does not exist", invalidErr)
	}
	if err != nil {
		return nil, fmt.Errorf("find parent directory: %w", err)
	}
	if parent.Kind != model.EntryKindDirectory {
		return nil, fmt.Errorf("%w: parent is not a directory", invalidErr)
	}
	return parent, nil
}

func (s *Service) ensureEntryAvailable(ctx context.Context, ownerID, parentID int64, name string) error {
	_, err := s.entries.FindOne(ctx, &model.EntryFilter{
		OwnerID:  db.Eq(ownerID),
		ParentID: db.Eq(parentID),
		Name:     db.Eq(name),
	})
	if err == nil {
		return drive.ErrEntryExists
	}
	if db.IsRecordNotFound(err) {
		return nil
	}
	return fmt.Errorf("check drive entry: %w", err)
}
