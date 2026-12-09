package idgen

import (
	"sync"
	"testing"
)

func TestSnowflakeUnique(t *testing.T) {
	generator, err := NewSnowflake(3)
	if err != nil {
		t.Fatalf("new snowflake: %v", err)
	}
	const total = 2000
	ids := make(chan int64, total)
	var wait sync.WaitGroup
	for i := 0; i < total; i++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			id, err := generator.Next()
			if err != nil {
				t.Errorf("next: %v", err)
				return
			}
			ids <- id
		}()
	}
	wait.Wait()
	close(ids)
	seen := make(map[int64]bool, total)
	for id := range ids {
		if id <= 0 {
			t.Fatalf("non-positive id: %d", id)
		}
		if seen[id] {
			t.Fatalf("duplicate id: %d", id)
		}
		seen[id] = true
	}
	if len(seen) != total {
		t.Fatalf("expected %d ids, got %d", total, len(seen))
	}
}

func TestSnowflakeWorkerRange(t *testing.T) {
	if _, err := NewSnowflake(-1); err == nil {
		t.Fatal("expected error for negative worker id")
	}
	if _, err := NewSnowflake(1024); err == nil {
		t.Fatal("expected error for worker id over 1023")
	}
}

func TestULIDFormat(t *testing.T) {
	seen := make(map[string]bool, 1000)
	allowed := make(map[byte]bool)
	for _, ch := range []byte(crockford) {
		allowed[ch] = true
	}
	for i := 0; i < 1000; i++ {
		value, err := NewULID()
		if err != nil {
			t.Fatalf("new ulid: %v", err)
		}
		if len(value) != 26 {
			t.Fatalf("expected 26 chars, got %d: %s", len(value), value)
		}
		for j := 0; j < len(value); j++ {
			if !allowed[value[j]] {
				t.Fatalf("invalid crockford char %q in %s", value[j], value)
			}
		}
		if seen[value] {
			t.Fatalf("duplicate ulid: %s", value)
		}
		seen[value] = true
	}
}
