package command

import (
	"sync"
	"time"
)

type cooldown struct {
	mu    sync.Mutex
	until map[string]time.Time
}

func (b *cooldown) admit(user string, delay time.Duration) bool {
	if delay <= 0 {
		return true
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.until == nil {
		b.until = make(map[string]time.Time)
	}
	now := time.Now()
	if b.until[user].After(now) {
		return false
	}
	for key, t := range b.until {
		if !t.After(now) {
			delete(b.until, key)
		}
	}
	b.until[user] = now.Add(delay)
	return true
}
