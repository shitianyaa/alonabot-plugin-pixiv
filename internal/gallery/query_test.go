package gallery

import (
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/model"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/provider"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/provider/pixiv"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/service"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/testutil"
)

func TestEnrichStats(t *testing.T) {
	var details atomic.Int32
	client := &pixiv.Client{Refresh: "synthetic", HTTP: &http.Client{Transport: testutil.Transport(func(r *http.Request) *http.Response {
		if r.URL.Host == "oauth.secure.pixiv.net" {
			return testutil.Response(200, `{"access_token":"synthetic","expires_in":3600}`)
		}
		details.Add(1)
		if r.URL.Path != "/v1/illust/detail" || r.URL.Query().Get("illust_id") != "2" {
			t.Errorf("unexpected request: %s", r.URL)
		}
		return testutil.Response(200, `{"illust":{"id":2,"total_view":42,"total_bookmarks":7}}`)
	})}}
	g := Gallery{Service: &service.Service{Sources: []provider.Provider{client}}}
	zero := 0
	records := []model.Work{
		{PID: "1", Stats: &model.Stats{Bookmarks: &zero, Views: &zero}},
		{PID: "2", Stats: &model.Stats{Bookmarks: &zero}},
	}
	g.enrichStats(t.Context(), records, "pixiv")
	got := records[1].Stats
	if details.Load() != 1 || got.Views == nil || *got.Views != 42 || got.Bookmarks == nil || *got.Bookmarks != 0 || got.Likes != nil {
		t.Fatalf("detail requests=%d stats=%+v", details.Load(), got)
	}
}

func TestRecentIsolation(t *testing.T) {
	g := &Gallery{}
	views := 42
	w := []model.Work{{PID: "1", Tags: []string{"sky"}, Stats: &model.Stats{Views: &views}}}
	for i := range recentSessionLimit {
		g.recent.record(strconv.Itoa(i), w)
	}
	g.recent.record("0", w)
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
	g.recent.record("new", w)
	if g.recent.size() != recentSessionLimit || len(g.RecentArtworks("new")) != 1 {
		t.Fatal("capacity")
	}
}

func TestCursorOwnership(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := &Gallery{}
		owner := cursorBinding{"a|b", "c"}
		token := g.artworkCursors.save(owner, artworkCursor{})
		if _, ok := g.artworkCursors.take(token, cursorBinding{"a", "b|c"}); ok {
			t.Fatal("foreign cursor")
		}
		if _, ok := g.userCursors.take(token, owner); ok {
			t.Fatal("cross-store cursor")
		}
		var wg sync.WaitGroup
		var count atomic.Int32
		for range 12 {
			wg.Go(func() {
				if _, ok := g.artworkCursors.take(token, owner); ok {
					count.Add(1)
				}
			})
		}
		wg.Wait()
		if count.Load() != 1 {
			t.Fatal(count.Load())
		}
		for range cursorLimit + 1 {
			token = g.artworkCursors.save(owner, artworkCursor{})
		}
		if g.artworkCursors.size() != cursorLimit {
			t.Fatal(g.artworkCursors.size())
		}
		time.Sleep(cursorTTL)
		if _, ok := g.artworkCursors.take(token, owner); ok {
			t.Fatal("expired cursor")
		}
	})
}
