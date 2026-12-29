package gallery

import (
	"crypto/rand"
	"maps"
	"sync"
	"time"
)

const (
	cursorLimit = 128
	cursorTTL   = 10 * time.Minute
)

type cursorBinding struct {
	session, user string
}

type cursorEntry[T any] struct {
	binding cursorBinding
	state   T
	expires time.Time
}

// cursorStore 是有界、带过期时间与所有权校验的一次性游标表。零值可用。
type cursorStore[T any] struct {
	mu    sync.Mutex
	items map[string]cursorEntry[T]
}

func (s *cursorStore[T]) save(binding cursorBinding, state T) string {
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.items == nil {
		s.items = make(map[string]cursorEntry[T])
	}
	maps.DeleteFunc(s.items, func(_ string, e cursorEntry[T]) bool { return !now.Before(e.expires) })
	if len(s.items) >= cursorLimit {
		for k := range s.items {
			delete(s.items, k)
			if len(s.items) < cursorLimit {
				break
			}
		}
	}
	token := rand.Text()
	s.items[token] = cursorEntry[T]{
		binding: binding,
		state:   state,
		expires: now.Add(cursorTTL),
	}
	return token
}

func (s *cursorStore[T]) take(token string, binding cursorBinding) (T, bool) {
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, ok := s.items[token]
	if !ok || !now.Before(entry.expires) || entry.binding != binding {
		if ok && !now.Before(entry.expires) {
			delete(s.items, token)
		}
		var zero T
		return zero, false
	}
	delete(s.items, token)
	return entry.state, true
}

func (s *cursorStore[T]) size() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.items)
}
