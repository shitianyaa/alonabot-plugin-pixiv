package service

import (
	"fmt"
	"maps"
	"sync"
	"time"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/model"
)

// recentWindow 是同一会话不重复发送同一作品页的时间。
const recentWindow = 10 * time.Minute

// recent 记录各会话选中的作品页，包括正在发送的，让同时进行的请求不会选中同一张。
//
// shortcut: 只存在内存中，重启后重新开始。如果时间延长到超过 Core 让空闲插件休眠的时间
// （默认 15 分钟），需要改为持久保存。
type recent struct {
	mu     sync.Mutex
	picked map[string]time.Time
}

func recentKey(session string, w model.Work) string {
	return fmt.Sprintf("%s %s %d", session, w.PID, w.Page)
}

// claim 为会话占用一页，最近已选中过时返回 false。repeat 为 true 时允许再次占用。
func (r *recent) claim(session string, w model.Work, repeat bool) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	maps.DeleteFunc(r.picked, func(_ string, at time.Time) bool { return time.Since(at) >= recentWindow })
	key := recentKey(session, w)
	if _, ok := r.picked[key]; ok && !repeat {
		return false
	}
	if r.picked == nil {
		r.picked = make(map[string]time.Time)
	}
	r.picked[key] = time.Now()
	return true
}

// release 取消占用，用于最终没有发出的作品。
func (r *recent) release(session string, w model.Work) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.picked, recentKey(session, w))
}
