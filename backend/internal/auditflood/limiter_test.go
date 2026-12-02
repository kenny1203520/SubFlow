package auditflood

import (
	"fmt"
	"sync"
	"testing"
	"time"
)

func TestLimiterWritesThenMarksOnceThenDropsUntilTheWindowEnds(t *testing.T) {
	limiter := New(3, time.Minute)
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	want := []Decision{Write, Write, Write, Mark, Drop, Drop}
	for i, expected := range want {
		if got := limiter.Admit("198.51.100.7", start.Add(time.Duration(i)*time.Second)); got != expected {
			t.Fatalf("row %d = %v, want %v", i, got, expected)
		}
	}
	if got := limiter.Admit("203.0.113.9", start); got != Write {
		t.Fatalf("another source was limited: %v", got)
	}
	if got := limiter.Admit("198.51.100.7", start.Add(time.Minute)); got != Write {
		t.Fatalf("new window still limited: %v", got)
	}
}

func TestLimiterBoundsDistinctSources(t *testing.T) {
	limiter := New(1, time.Minute)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < maxSources; i++ {
		limiter.Admit(fmt.Sprintf("source-%d", i), now)
	}
	if got := limiter.Admit("fresh-a", now); got != Write {
		t.Fatalf("first overflow row = %v", got)
	}
	if got := limiter.Admit("fresh-b", now); got != Mark {
		t.Fatalf("overflow sources should share one bucket, got %v", got)
	}
	if len(limiter.sources) > maxSources+1 {
		t.Fatalf("limiter grew to %d sources", len(limiter.sources))
	}
	if got := limiter.Admit("fresh-c", now.Add(time.Minute)); got != Write {
		t.Fatalf("expired sources were not pruned: %v", got)
	}
	if len(limiter.sources) != 1 {
		t.Fatalf("expected pruning to leave one source, got %d", len(limiter.sources))
	}
}

func TestLimiterIsSafeForConcurrentUse(t *testing.T) {
	limiter := New(50, time.Minute)
	now := time.Now()
	var wg sync.WaitGroup
	counts := make([]int, 3)
	var mu sync.Mutex
	for i := 0; i < 200; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			decision := limiter.Admit("192.0.2.1", now)
			mu.Lock()
			counts[decision]++
			mu.Unlock()
		}()
	}
	wg.Wait()
	if counts[Write] != 50 || counts[Mark] != 1 || counts[Drop] != 149 {
		t.Fatalf("concurrent decisions = %v", counts)
	}
}
