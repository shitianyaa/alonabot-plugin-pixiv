package gallery

import (
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/model"
)

func TestRecentIsolation(t *testing.T) {
	g := &Gallery{}
	views := 42
	w := []model.Work{{PID: "1", Tags: []string{"sky"}, Stats: &model.Stats{Views: &views}}}
	for i := range recentSessionLimit {
		g.recordRecent(strconv.Itoa(i), w)
	}
	g.recordRecent("0", w)
	w[0].Tags[0] = "other"
	views = 0
	got := g.RecentArtworks("1")
	if len(got) != 1 || got[0].Tags[0] != "sky" || *got[0].Stats.Views != 42 {
		t.Fatal("session lost or aliased", got)
	}
	*got[0].Stats.Views = 1
	if *g.RecentArtworks("1")[0].Stats.Views != 42 {
		t.Fatal("shared stats")
	}
	g.recordRecent("new", w)
	if len(g.recent) != recentSessionLimit || len(g.RecentArtworks("new")) != 1 {
		t.Fatal("capacity")
	}
}

func TestCursorOwnership(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := &Gallery{}
		owner := cursorBinding{"a|b", "c", false}
		token := g.saveCursor(cursorState{binding: owner})
		for _, other := range []cursorBinding{{"a", "b|c", false}, {"a|b", "c", true}} {
			if _, ok := g.takeCursor(token, other); ok {
				t.Fatal("foreign cursor")
			}
		}
		var wg sync.WaitGroup
		var count atomic.Int32
		for range 12 {
			wg.Go(func() {
				if _, ok := g.takeCursor(token, owner); ok {
					count.Add(1)
				}
			})
		}
		wg.Wait()
		if count.Load() != 1 {
			t.Fatal(count.Load())
		}
		for range cursorLimit + 1 {
			token = g.saveCursor(cursorState{binding: owner})
		}
		if len(g.cursors) != cursorLimit {
			t.Fatal(len(g.cursors))
		}
		time.Sleep(cursorTTL)
		if _, ok := g.takeCursor(token, owner); ok {
			t.Fatal("expired cursor")
		}
	})
}
