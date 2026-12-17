package admin

import (
	"context"
	"testing"

	"github.com/syncnest-io/syncnest-server/pkg/cache"
)

func TestLoginProtectorLocksAfterRepeatedFailures(t *testing.T) {
	protector := newLoginProtector(cache.NewMemory(), nil)
	ctx := context.Background()
	for attempt := int64(1); attempt <= loginFailureLimit; attempt++ {
		locked, count, err := protector.recordFailure(ctx, "Admin")
		if err != nil || count != attempt {
			t.Fatalf("recordFailure() = locked=%v count=%d err=%v", locked, count, err)
		}
		if locked != (attempt == loginFailureLimit) {
			t.Fatalf("recordFailure() locked=%v on attempt %d", locked, attempt)
		}
	}
	allowed, retryAfter, err := protector.allow(ctx, "admin")
	if err != nil || allowed || retryAfter != loginFailureWindow {
		t.Fatalf("allow() after lock = allowed=%v retry=%s err=%v", allowed, retryAfter, err)
	}

	protector.clearFailure(ctx, "admin")
	allowed, _, err = protector.allow(ctx, "admin")
	if err != nil || !allowed {
		t.Fatalf("allow() after clear = allowed=%v err=%v", allowed, err)
	}
}
