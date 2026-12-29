package gallery

import (
	"slices"
	"sync"
	"time"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/model"
)

const recentSessionLimit = 128

type recentEntry struct {
	works []model.Work
	at    time.Time
}

// recentCache 维护各会话最近一次确认送达的作品摘要，最多保留 recentSessionLimit 个会话。零值可用。
type recentCache struct {
	mu      sync.Mutex
	entries map[string]recentEntry
}

func (c *recentCache) record(session string, works []model.Work) {
	if session == "" || len(works) == 0 {
		return
	}
	copied := copyWorks(works)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = make(map[string]recentEntry)
	}
	if _, ok := c.entries[session]; !ok && len(c.entries) >= recentSessionLimit {
		var oldest string
		for k, v := range c.entries {
			if oldest == "" || v.at.Before(c.entries[oldest].at) {
				oldest = k
			}
		}
		delete(c.entries, oldest)
	}
	c.entries[session] = recentEntry{works: copied, at: time.Now()}
}

func (c *recentCache) get(session string) []model.Work {
	c.mu.Lock()
	src := c.entries[session].works
	c.mu.Unlock()
	return copyWorks(src)
}

func (c *recentCache) size() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.entries)
}

func copyWorks(works []model.Work) []model.Work {
	out := slices.Clone(works)
	for i, w := range out {
		out[i].Tags = slices.Clone(w.Tags)
		if w.Stats != nil {
			stats := *w.Stats
			for _, v := range []**int{&stats.Likes, &stats.Bookmarks, &stats.Views} {
				if *v != nil {
					n := **v
					*v = &n
				}
			}
			out[i].Stats = &stats
		}
	}
	return out
}
