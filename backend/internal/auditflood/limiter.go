// Package auditflood caps how many anonymous audit rows one client source can
// write per time window, so unauthenticated requests cannot flood audit_logs.
package auditflood

import (
	"sync"
	"time"
)

// Decision says what to do with one anonymous audit row.
type Decision int

const (
	// Write keeps the row as is.
	Write Decision = iota
	// Mark replaces the row with one suppression marker; the source just
	// crossed its limit for this window.
	Mark
	// Drop discards the row; the window's marker is already written.
	Drop
)

// maxSources bounds memory when many distinct sources appear at once. Past
// it, unknown sources share one overflow bucket.
const maxSources = 10000

const overflowSource = "*"

type bucket struct {
	start time.Time
	count int
}

// Limiter is a fixed-window counter per source. It is safe for concurrent use.
type Limiter struct {
	limit  int
	window time.Duration

	mu      sync.Mutex
	sources map[string]*bucket
}

func New(limit int, window time.Duration) *Limiter {
	return &Limiter{limit: limit, window: window, sources: map[string]*bucket{}}
}

// Admit counts one row for source at now and decides its fate.
func (l *Limiter) Admit(source string, now time.Time) Decision {
	l.mu.Lock()
	defer l.mu.Unlock()
	current := l.sources[source]
	if current == nil && len(l.sources) >= maxSources {
		l.pruneExpired(now)
		if len(l.sources) >= maxSources {
			source = overflowSource
			current = l.sources[source]
		}
	}
	if current == nil || now.Sub(current.start) >= l.window {
		current = &bucket{start: now}
		l.sources[source] = current
	}
	current.count++
	switch {
	case current.count <= l.limit:
		return Write
	case current.count == l.limit+1:
		return Mark
	}
	return Drop
}

func (l *Limiter) pruneExpired(now time.Time) {
	for source, current := range l.sources {
		if now.Sub(current.start) >= l.window {
			delete(l.sources, source)
		}
	}
}
