package service

import (
	"maps"
	"sync"
	"time"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/model"
)

// recentWindow 是同一会话不重复发送同一作品页的时间。
const recentWindow = 10 * time.Minute

// recent 记录各会话选中的作品页，包括正在发送的，让同时进行的请求不会选中同一张。
type recent struct {
	mu     sync.Mutex
	picked map[pageKey]pick
}

type pageKey struct {
	session, pid string
	page         int
}

type pick struct {
	pending int
	until   time.Time
}

// claim 每次下载独立占用，允许指定作品与其他请求并行。
func (r *recent) claim(session string, w model.Work, repeat bool) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now()
	maps.DeleteFunc(r.picked, func(_ pageKey, p pick) bool { return p.pending == 0 && !now.Before(p.until) })
	k := pageKey{session, w.PID, w.Page}
	p, ok := r.picked[k]
	if ok && !repeat {
		return false
	}
	if r.picked == nil {
		r.picked = make(map[pageKey]pick)
	}
	p.pending++
	r.picked[k] = p
	return true
}

func (r *recent) finish(session string, w model.Work, keep bool) {
	if session == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	k := pageKey{session, w.PID, w.Page}
	p := r.picked[k]
	if p.pending == 0 {
		return
	}
	p.pending--
	if keep {
		p.until = time.Now().Add(recentWindow)
	}
	if p.pending == 0 && !time.Now().Before(p.until) {
		delete(r.picked, k)
		return
	}
	r.picked[k] = p
}
