package pixiv

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/model"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/provider"
)

type mock func(*http.Request) (int, string)

func (f mock) RoundTrip(req *http.Request) (*http.Response, error) {
	status, body := f(req)
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func api(t *testing.T, fn mock) (*Client, *atomic.Int32) {
	var count atomic.Int32
	handler := mock(func(r *http.Request) (int, string) {
		if r.URL.Host == "oauth.secure.pixiv.net" {
			if r.Method != "POST" || r.FormValue("refresh_token") != "synthetic" || r.Header.Get("X-Client-Time") == "" {
				t.Error("bad token request")
			}
			return 200, fmt.Sprintf(`{"response":{"access_token":"t%d","expires_in":3600}}`, count.Add(1))
		}
		if r.URL.Host != "app-api.pixiv.net" || !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer t") {
			t.Error("wrong api request")
		}
		return fn(r)
	})
	return &Client{HTTP: &http.Client{Transport: handler}, Refresh: "synthetic"}, &count
}

func TestPageAndRefresh(t *testing.T) {
	c, auth := api(t, func(r *http.Request) (int, string) {
		if r.Header.Get("Authorization") == "Bearer t1" {
			return 401, ""
		}
		if r.URL.Path != "/v1/illust/detail" || r.URL.Query().Get("illust_id") != "21" {
			t.Error("wrong detail request")
		}
		return 200, `{"illust":{"id":21,"page_count":2,"x_restrict":0,"tags":[{"name":"a","translated_name":"b"}],"meta_pages":[{"image_urls":{"original":"one"}},{"image_urls":{"original":"two"}}]}}`
	})
	q := model.Query{Mode: model.Artwork, PID: "21", Page: 2, Quality: "original"}
	batch, err := c.Fetch(t.Context(), q, "")
	if err != nil || len(batch.Works) != 1 || batch.Works[0].URL != "two" || batch.Works[0].Tags[1] != "b" || auth.Load() != 2 {
		t.Fatal(batch, err)
	}
	q.PreferSameArtworkPages = true
	batch, err = c.Fetch(t.Context(), q, "")
	if err != nil || len(batch.Works) != 2 || batch.Works[1].Page != 1 || batch.Works[1].URL != "one" {
		t.Fatal("missing alternate page", batch, err)
	}
	q.Page = 3
	if _, err = c.Fetch(t.Context(), q, ""); err != provider.ErrPage || auth.Load() != 2 {
		t.Fatal("page replaced or token not reused", err)
	}
}

func TestConcurrentToken(t *testing.T) {
	c, auth := api(t, func(r *http.Request) (int, string) { return 200, `{"illusts":[]}` })
	var wg sync.WaitGroup
	for range 12 {
		wg.Go(func() {
			if _, err := c.Fetch(t.Context(), model.Query{Mode: model.Ranking, Rank: "day"}, ""); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if auth.Load() != 1 {
		t.Fatal("duplicate refresh", auth.Load())
	}
}

func TestSearchCursor(t *testing.T) {
	c, _ := api(t, func(r *http.Request) (int, string) {
		q := r.URL.Query()
		if q.Get("word") != "a b" || q.Get("sort") != "date_desc" || q.Get("search_target") != "partial_match_for_tags" {
			t.Error("conditions lost")
		}
		if q.Get("offset") == "30" {
			return 200, `{"illusts":[]}`
		}
		return 200, `{"illusts":[{"id":1}],"next_url":"https://app-api.pixiv.net/v1/search/illust?offset=30&word=changed"}`
	})
	q := model.Query{Mode: model.Search, Tag: "a b", Page: 1}
	b, err := c.Fetch(t.Context(), q, "")
	if err != nil || b.Next != "offset=30" || b.Works[0].Rating != -1 {
		t.Fatal(b, err)
	}
	b, err = c.Fetch(t.Context(), q, b.Next)
	if err != nil || b.Next != "" {
		t.Fatal(b, err)
	}
	for _, raw := range []string{base + "illust/ranking?offset=30", "https://example.org/v1/search/illust?offset=30", base + "search/illust?offset=-1", base + "search/illust?offset=1&offset=2"} {
		if continuation(raw, "search/illust") != "" {
			t.Error(raw)
		}
	}
	for _, cursor := range []string{"word=other&offset=1", "offset=1&offset=2", "offset=-1", "viewed[]=1"} {
		if _, err := c.Fetch(t.Context(), q, cursor); err != provider.ErrAPI {
			t.Fatal(cursor, err)
		}
		if _, _, err := c.SearchUsers(t.Context(), "sky", cursor); err != provider.ErrAPI {
			t.Fatal(cursor, err)
		}
	}
	if got := continuationFor(baseV2+"illust/related?offset=30&seed_illust_ids[]=1&viewed[]=2", "/v2/illust/related", "illust/related"); got == "" {
		t.Fatal("v2 related continuation rejected")
	}
}

func TestAnonymousWebFallback(t *testing.T) {
	c := &Client{HTTP: &http.Client{Transport: mock(func(r *http.Request) (int, string) {
		if r.Header.Get("Authorization") != "" {
			t.Error("unexpected auth header")
		}
		switch r.URL.Path {
		case "/ajax/illust/21":
			return 200, `{"error":false,"body":{"illustId":"21","title":"t","illustType":0,"userId":"7","userName":"u","xRestrict":0,"pageCount":2,"width":800,"height":1200,"likeCount":11,"bookmarkCount":22,"viewCount":33,"tags":{"tags":[{"tag":"sky","translation":{"zh":"天空"}}]},"urls":{"original":"https://i.pximg.net/orig0","regular":"https://i.pximg.net/reg0","small":"https://i.pximg.net/sm0"}}}`
		case "/ajax/illust/21/pages":
			return 200, `{"error":false,"body":[{"urls":{"original":"https://i.pximg.net/orig0","regular":"https://i.pximg.net/reg0","small":"https://i.pximg.net/sm0"},"width":800,"height":1200},{"urls":{"original":"https://i.pximg.net/orig1","regular":"https://i.pximg.net/reg1","small":"https://i.pximg.net/sm1"},"width":900,"height":1000}]}`
		case "/ajax/illust/99":
			return 200, `{"error":false,"body":{"illustId":"99","xRestrict":1,"pageCount":1}}`
		case "/ranking.php":
			if r.URL.Query().Get("mode") != "weekly" || r.URL.Query().Get("date") != "20260101" {
				t.Errorf("bad ranking query: %s", r.URL.RawQuery)
			}
			return 200, `{"contents":[{"illust_id":55,"title":"r","user_id":8,"user_name":"a","url":"https://i.pximg.net/c/240x480/img-master/img/2026/01/01/55_p0_master1200.jpg","width":600,"height":800,"illust_type":"0","illust_page_count":"1","is_masked":false,"illust_content_type":{"sexual":0}},{"illust_id":56,"url":"https://i.pximg.net/c/240x480/img-master/img/2026/01/01/56_p0_master1200.jpg","is_masked":true,"illust_content_type":{"sexual":1}}],"next":2}`
		default:
			return 404, ""
		}
	})}}
	traits := c.Traits()
	if !traits.Supports(model.Query{Mode: model.Artwork}) || !traits.Supports(model.Query{Mode: model.Ranking}) || traits.Supports(model.Query{Mode: model.Search}) {
		t.Fatalf("unexpected anonymous traits: %+v", traits)
	}
	b, err := c.Fetch(t.Context(), model.Query{Mode: model.Artwork, PID: "21", Page: 2, Quality: "original"}, "")
	if err != nil || len(b.Works) != 1 || b.Works[0].URL != "https://i.pximg.net/orig1" || b.Works[0].FallbackURL != "https://i.pximg.net/reg1" || b.Works[0].AuthorID != "7" || b.Works[0].Width != 900 {
		t.Fatalf("web artwork failed: %+v %v", b, err)
	}
	if _, err = c.Fetch(t.Context(), model.Query{Mode: model.Artwork, PID: "99", Page: 1, Quality: "original"}, ""); err != provider.ErrAuthRequired {
		t.Fatalf("expected ErrAuthRequired for r18, got %v", err)
	}
	rb, err := c.Fetch(t.Context(), model.Query{Mode: model.Ranking, Rank: "week", Date: "2026-01-01", Quality: "large"}, "")
	if err != nil || len(rb.Works) != 1 || rb.Works[0].URL != "https://i.pximg.net/img-master/img/2026/01/01/55_p0_master1200.jpg" || rb.Next != "p=2" {
		t.Fatalf("web ranking failed: %+v %v", rb, err)
	}
	stats, err := c.FetchStats(t.Context(), "21")
	if err != nil || stats.Likes == nil || *stats.Likes != 11 || stats.Bookmarks == nil || *stats.Bookmarks != 22 || stats.Views == nil || *stats.Views != 33 {
		t.Fatalf("stats failed: %+v %v", stats, err)
	}
	if _, err = c.Fetch(t.Context(), model.Query{Mode: model.Author, AuthorID: "7"}, ""); err != provider.ErrAuthRequired {
		t.Fatalf("expected ErrAuthRequired for author, got %v", err)
	}
}

func TestExtendedModesAndUsers(t *testing.T) {
	c, _ := api(t, func(r *http.Request) (int, string) {
		switch r.URL.Path {
		case "/v1/user/illusts":
			if r.URL.Query().Get("user_id") != "7" {
				t.Error("bad user_id")
			}
			return 200, `{"illusts":[{"id":10,"title":"a","user":{"id":7,"name":"n"},"type":"ugoira","x_restrict":0,"page_count":1,"meta_single_page":{"original_image_url":"u"}}]}`
		case "/v2/illust/related":
			if r.URL.Query().Get("illust_id") != "21" {
				t.Error("bad related illust_id")
			}
			return 200, `{"illusts":[{"id":11,"x_restrict":0,"page_count":1,"total_view":5,"total_bookmarks":3,"meta_single_page":{"original_image_url":"u"},"image_urls":{"large":"l"}}],"next_url":"https://app-api.pixiv.net/v2/illust/related?offset=30&seed_illust_ids[]=21"}`
		case "/v1/search/user":
			return 200, `{"user_previews":[{"user":{"id":7,"name":"n","account":"acc"}}],"next_url":"https://app-api.pixiv.net/v1/search/user?offset=30"}`
		case "/v1/user/detail":
			return 200, `{"user":{"id":7,"name":"n","account":"acc"}}`
		default:
			return 404, ""
		}
	})
	ab, err := c.Fetch(t.Context(), model.Query{Mode: model.Author, AuthorID: "7", Quality: "original"}, "")
	if err != nil || len(ab.Works) != 1 || !ab.Works[0].Ugoira || ab.Works[0].AuthorID != "7" {
		t.Fatalf("author failed: %+v %v", ab, err)
	}
	rb, err := c.Fetch(t.Context(), model.Query{Mode: model.Related, PID: "21", Quality: "original"}, "")
	if err != nil || len(rb.Works) != 1 || rb.Works[0].FallbackURL != "l" || rb.Works[0].Stats == nil || *rb.Works[0].Stats.Views != 5 || rb.Next == "" {
		t.Fatalf("related failed: %+v %v", rb, err)
	}
	users, next, err := c.SearchUsers(t.Context(), "n", "")
	if err != nil || len(users) != 1 || users[0].ID != "7" || next != "offset=30" {
		t.Fatalf("search users failed: %+v %q %v", users, next, err)
	}
	user, err := c.GetUser(t.Context(), "7")
	if err != nil || user.Account != "acc" {
		t.Fatalf("get user failed: %+v %v", user, err)
	}
}

func TestAnonymousRestrictions(t *testing.T) {
	for _, tc := range []struct {
		status int
		body   string
		want   error
	}{
		{404, "", provider.ErrPage}, {503, "", provider.ErrAPI}, {200, `{"error":true}`, provider.ErrPage},
		{200, `{"body":{"illustId":"1","urls":{"original":"image"}}}`, provider.ErrAPI},
		{200, `{"body":{"illustId":"1","xRestrict":1}}`, provider.ErrAuthRequired},
		{200, `{"body":{"illustId":"1","xRestrict":2}}`, provider.ErrPage},
		{200, `{"body":{"illustId":"1","xRestrict":0,"is_masked":true}}`, provider.ErrPage},
	} {
		c := &Client{HTTP: &http.Client{Transport: mock(func(*http.Request) (int, string) { return tc.status, tc.body })}}
		if _, err := c.Fetch(t.Context(), model.Query{Mode: model.Artwork, PID: "1", Quality: "original"}, ""); err != tc.want {
			t.Error("detail", err)
		}
		if _, err := c.FetchStats(t.Context(), "1"); err != tc.want {
			t.Error("stats", err)
		}
	}
	for _, fields := range []string{`"is_masked":true,"illust_content_type":{"sexual":0}`, `"is_masked":false`, `"is_masked":false,"illust_content_type":{"sexual":1}`, `"is_masked":false,"x_restrict":2`} {
		c := &Client{HTTP: &http.Client{Transport: mock(func(*http.Request) (int, string) {
			return 200, `{"contents":[{"illust_id":1,"url":"https://i.pximg.net/c/240x480/img-master/img/2026/01/01/1_p0_master1200.jpg",` + fields + `}],"next":2.5}`
		})}}
		if b, err := c.Fetch(t.Context(), model.Query{Mode: model.Ranking, Rank: "day"}, ""); err != nil || len(b.Works) != 0 || b.Next != "" {
			t.Fatal(fields, err)
		}
	}
}

func TestTokenWaitCancellation(t *testing.T) {
	started, unblock := make(chan struct{}), make(chan struct{})
	c := &Client{Refresh: "synthetic", HTTP: &http.Client{Transport: mock(func(*http.Request) (int, string) {
		close(started)
		<-unblock
		return 503, ""
	})}}
	first := make(chan error, 1)
	go func() { _, err := c.token(t.Context(), ""); first <- err }()
	<-started
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	second := make(chan error, 1)
	go func() { _, err := c.token(ctx, ""); second <- err }()
	select {
	case err := <-second:
		if err != provider.ErrAPI {
			t.Error(err)
		}
	case <-time.After(time.Second):
		t.Error("canceled waiter blocked on token refresh")
	}
	close(unblock)
	if err := <-first; err != provider.ErrAPI {
		t.Fatal(err)
	}
}

func TestRankingAndSearchParameters(t *testing.T) {
	for _, tc := range []struct{ rank, web string }{
		{"day", "daily"}, {"week", "weekly"}, {"month", "monthly"}, {"week_rookie", "rookie"},
		{"week_original", "original"}, {"day_male", "male"}, {"day_female", "female"},
	} {
		q := model.Query{Mode: model.Ranking, Rank: tc.rank, Date: "2026-01-01"}
		app, _ := api(t, func(r *http.Request) (int, string) {
			v := r.URL.Query()
			if r.URL.Path != "/v1/illust/ranking" || v.Get("mode") != tc.rank || v.Get("date") != q.Date {
				t.Error(tc.rank)
			}
			return 200, `{"illusts":[]}`
		})
		web := &Client{HTTP: &http.Client{Transport: mock(func(r *http.Request) (int, string) {
			v := r.URL.Query()
			if r.URL.Path != "/ranking.php" || v.Get("mode") != tc.web || v.Get("date") != "20260101" || v.Get("format") != "json" {
				t.Error(tc.web)
			}
			return 200, `{"contents":[]}`
		})}}
		for _, c := range []*Client{app, web} {
			if _, err := c.Fetch(t.Context(), q, ""); err != nil {
				t.Fatal(err)
			}
		}
	}
	q := model.Query{Mode: model.Search, Tag: "sky", SearchTarget: "title_and_caption", Sort: "date_asc", StartDate: "2026-01-01", EndDate: "2026-01-02"}
	c, _ := api(t, func(r *http.Request) (int, string) {
		v := r.URL.Query()
		if v.Get("word") != q.Tag || v.Get("search_target") != q.SearchTarget || v.Get("sort") != q.Sort || v.Get("start_date") != q.StartDate || v.Get("end_date") != q.EndDate || v.Get("offset") != "30" {
			t.Error("advanced query changed")
		}
		return 200, `{"illusts":[]}`
	})
	if _, err := c.Fetch(t.Context(), q, "offset=30"); err != nil {
		t.Fatal(err)
	}
}
