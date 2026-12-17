package cache

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

func TestMemoryLifecycleAndExpiration(t *testing.T) {
	ctx := context.Background()
	currentTime := time.Unix(1_700_000_000, 0)
	store := NewMemory()
	store.currentTime = func() time.Time { return currentTime }

	value := []byte("value")
	if err := store.Set(ctx, "key", value, time.Minute); err != nil {
		t.Fatalf("Set() error = %v", err)
	}
	value[0] = 'X'
	got, err := store.Get(ctx, "key")
	if err != nil || string(got) != "value" {
		t.Fatalf("Get() = %q, %v", got, err)
	}
	got[0] = 'X'
	got, err = store.Get(ctx, "key")
	if err != nil || string(got) != "value" {
		t.Fatalf("Get() after mutation = %q, %v", got, err)
	}

	currentTime = currentTime.Add(time.Minute)
	if _, err := store.Get(ctx, "key"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get() expired error = %v, want ErrNotFound", err)
	}

	if err := store.Set(ctx, "persistent", []byte("value"), 0); err != nil {
		t.Fatal(err)
	}
	currentTime = currentTime.Add(24 * time.Hour)
	if _, err := store.Get(ctx, "persistent"); err != nil {
		t.Fatalf("Get() persistent error = %v", err)
	}
	if err := store.Delete(ctx, "persistent"); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if _, err := store.Get(ctx, "persistent"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get() deleted error = %v, want ErrNotFound", err)
	}
}

func TestMemoryCompareOperations(t *testing.T) {
	ctx := context.Background()
	store := NewMemory()
	if err := store.Set(ctx, "key", []byte("old"), 0); err != nil {
		t.Fatal(err)
	}

	swapped, err := store.CompareAndSwap(ctx, "key", []byte("wrong"), []byte("new"), time.Minute)
	if err != nil || swapped {
		t.Fatalf("CompareAndSwap() mismatch = %v, %v", swapped, err)
	}
	swapped, err = store.CompareAndSwap(ctx, "key", []byte("old"), []byte("new"), time.Minute)
	if err != nil || !swapped {
		t.Fatalf("CompareAndSwap() = %v, %v", swapped, err)
	}

	deleted, err := store.CompareAndDelete(ctx, "key", []byte("wrong"))
	if err != nil || deleted {
		t.Fatalf("CompareAndDelete() mismatch = %v, %v", deleted, err)
	}
	deleted, err = store.CompareAndDelete(ctx, "key", []byte("new"))
	if err != nil || !deleted {
		t.Fatalf("CompareAndDelete() = %v, %v", deleted, err)
	}
}

func TestMemoryIncrementUsesAtomicFixedWindow(t *testing.T) {
	ctx := context.Background()
	store := NewMemory()
	if count, err := store.Increment(ctx, "counter", time.Minute); err != nil || count != 1 {
		t.Fatalf("Increment() first = %d, %v", count, err)
	}
	if count, err := store.Increment(ctx, "counter", time.Second); err != nil || count != 2 {
		t.Fatalf("Increment() second = %d, %v", count, err)
	}
	if got, err := store.Get(ctx, "counter"); err != nil || string(got) != "2" {
		t.Fatalf("Get(counter) = %q, %v", got, err)
	}
}

func TestMemoryEvictsLeastRecentlyUsed(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryWithCapacity(2)
	if err := store.Set(ctx, "first", []byte("1"), 0); err != nil {
		t.Fatal(err)
	}
	if err := store.Set(ctx, "second", []byte("2"), 0); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Get(ctx, "first"); err != nil {
		t.Fatalf("Get(first) error = %v", err)
	}
	if err := store.Set(ctx, "third", []byte("3"), 0); err != nil {
		t.Fatal(err)
	}

	if _, err := store.Get(ctx, "second"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get(second) error = %v, want ErrNotFound", err)
	}
	for _, key := range []string{"first", "third"} {
		if _, err := store.Get(ctx, key); err != nil {
			t.Fatalf("Get(%s) error = %v", key, err)
		}
	}
}

func TestMemoryUpdateRefreshesRecency(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryWithCapacity(2)
	if err := store.Set(ctx, "first", []byte("1"), 0); err != nil {
		t.Fatal(err)
	}
	if err := store.Set(ctx, "second", []byte("2"), 0); err != nil {
		t.Fatal(err)
	}
	if err := store.Set(ctx, "first", []byte("updated"), 0); err != nil {
		t.Fatal(err)
	}
	if err := store.Set(ctx, "third", []byte("3"), 0); err != nil {
		t.Fatal(err)
	}

	if _, err := store.Get(ctx, "second"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get(second) error = %v, want ErrNotFound", err)
	}
	got, err := store.Get(ctx, "first")
	if err != nil || string(got) != "updated" {
		t.Fatalf("Get(first) = %q, %v", got, err)
	}
}

func TestNewMemoryWithCapacityRejectsInvalidCapacity(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("NewMemoryWithCapacity(0) did not panic")
		}
	}()
	NewMemoryWithCapacity(0)
}

func TestMemoryCompareAndSwapIsAtomic(t *testing.T) {
	ctx := context.Background()
	store := NewMemory()
	if err := store.Set(ctx, "key", []byte("old"), 0); err != nil {
		t.Fatal(err)
	}

	const workers = 32
	var waitGroup sync.WaitGroup
	waitGroup.Add(workers)
	results := make(chan bool, workers)
	for range workers {
		go func() {
			defer waitGroup.Done()
			swapped, err := store.CompareAndSwap(ctx, "key", []byte("old"), []byte("new"), 0)
			if err != nil {
				t.Errorf("CompareAndSwap() error = %v", err)
			}
			results <- swapped
		}()
	}
	waitGroup.Wait()
	close(results)

	successes := 0
	for swapped := range results {
		if swapped {
			successes++
		}
	}
	if successes != 1 {
		t.Fatalf("successful swaps = %d, want 1", successes)
	}
}

func TestMemoryHonorsCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	store := NewMemory()
	if err := store.Set(ctx, "key", []byte("value"), 0); !errors.Is(err, context.Canceled) {
		t.Fatalf("Set() error = %v, want context.Canceled", err)
	}
}
