package command

import (
	"sync"
	"time"
)

// cooldown 限制每个用户使用指令的频率，零值可用。
type cooldown struct {
	mu    sync.Mutex
	until map[string]time.Time // 用户可以再次使用的时间。
}

// admit 报告用户现在能否使用指令，允许时开始新的冷却。delay 为 0 时不限制。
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
