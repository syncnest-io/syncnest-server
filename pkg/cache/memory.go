package cache

import (
	"bytes"
	"container/list"
	"context"
	"strconv"
	"sync"
	"time"
)

const DefaultMemoryCapacity = 10_000

type memoryEntry struct {
	key       string
	value     []byte
	expiresAt time.Time
}

type Memory struct {
	mu          sync.Mutex
	entries     map[string]*list.Element
	recency     *list.List
	capacity    int
	currentTime func() time.Time
}

var _ Cache = (*Memory)(nil)

func NewMemory() *Memory {
	return NewMemoryWithCapacity(DefaultMemoryCapacity)
}

func NewMemoryWithCapacity(capacity int) *Memory {
	if capacity <= 0 {
		panic("cache: memory capacity must be positive")
	}
	return &Memory{
		entries:     make(map[string]*list.Element, capacity),
		recency:     list.New(),
		capacity:    capacity,
		currentTime: time.Now,
	}
}

func (m *Memory) Set(ctx context.Context, key string, value []byte, ttl time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	entry := &memoryEntry{key: key, value: clone(value), expiresAt: expiresAt(m.currentTime(), ttl)}
	if element, ok := m.entries[key]; ok {
		element.Value = entry
		m.recency.MoveToFront(element)
		return nil
	}
	m.entries[key] = m.recency.PushFront(entry)
	if m.recency.Len() > m.capacity {
		m.removeElement(m.recency.Back())
	}
	return nil
}

func (m *Memory) Increment(ctx context.Context, key string, ttl time.Duration) (int64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if element, ok := m.entries[key]; ok {
		entry, valid := m.get(key)
		if valid {
			value, err := strconv.ParseInt(string(entry.value), 10, 64)
			if err != nil {
				return 0, err
			}
			value++
			entry.value = []byte(strconv.FormatInt(value, 10))
			m.recency.MoveToFront(element)
			return value, nil
		}
	}
	entry := &memoryEntry{key: key, value: []byte("1"), expiresAt: expiresAt(m.currentTime(), ttl)}
	m.entries[key] = m.recency.PushFront(entry)
	if m.recency.Len() > m.capacity {
		m.removeElement(m.recency.Back())
	}
	return 1, nil
}

func (m *Memory) Get(ctx context.Context, key string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	entry, ok := m.get(key)
	if !ok {
		return nil, ErrNotFound
	}
	return clone(entry.value), nil
}

func (m *Memory) Delete(ctx context.Context, key string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if element, ok := m.entries[key]; ok {
		m.removeElement(element)
	}
	return nil
}

func (m *Memory) CompareAndSwap(ctx context.Context, key string, oldValue, newValue []byte, ttl time.Duration) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	entry, ok := m.get(key)
	if !ok || !bytes.Equal(entry.value, oldValue) {
		return false, nil
	}
	entry.value = clone(newValue)
	entry.expiresAt = expiresAt(m.currentTime(), ttl)
	return true, nil
}

func (m *Memory) CompareAndDelete(ctx context.Context, key string, value []byte) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	entry, ok := m.get(key)
	if !ok || !bytes.Equal(entry.value, value) {
		return false, nil
	}
	m.removeElement(m.entries[key])
	return true, nil
}

func (m *Memory) get(key string) (*memoryEntry, bool) {
	element, ok := m.entries[key]
	if !ok {
		return nil, false
	}
	entry := element.Value.(*memoryEntry)
	if !entry.expiresAt.IsZero() && !m.currentTime().Before(entry.expiresAt) {
		m.removeElement(element)
		return nil, false
	}
	m.recency.MoveToFront(element)
	return entry, true
}

func (m *Memory) removeElement(element *list.Element) {
	entry := element.Value.(*memoryEntry)
	delete(m.entries, entry.key)
	m.recency.Remove(element)
}

func expiresAt(now time.Time, ttl time.Duration) time.Time {
	if ttl <= 0 {
		return time.Time{}
	}
	return now.Add(ttl)
}

func clone(value []byte) []byte {
	return append([]byte(nil), value...)
}
