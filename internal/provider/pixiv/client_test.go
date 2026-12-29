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

func TestWithoutTokenRequiresAuth(t *testing.T) {
	c := &Client{HTTP: &http.Client{Transport: mock(func(r *http.Request) (int, string) {
		t.Fatalf("unexpected request without token: %s", r.URL)
		return 500, ""
	})}}
	traits := c.Traits()
	if len(traits.Modes) != 0 || traits.Supports(model.Query{Mode: model.Artwork}) || traits.Supports(model.Query{Mode: model.Ranking}) {
		t.Fatalf("unexpected traits without token: %+v", traits)
	}
	for _, q := range []model.Query{
		{Mode: model.Artwork, PID: "21", Page: 1},
		{Mode: model.Ranking, Rank: "day"},
		{Mode: model.Author, AuthorID: "7"},
		{Mode: model.Search, Tag: "sky"},
	} {
		if _, err := c.Fetch(t.Context(), q, ""); err != provider.ErrAuthRequired {
			t.Errorf("mode=%s want ErrAuthRequired, got %v", q.Mode, err)
		}
	}
	if _, err := c.FetchStats(t.Context(), "21"); err != provider.ErrAuthRequired {
		t.Fatalf("FetchStats want ErrAuthRequired, got %v", err)
	}
}

func TestExtendedModesAndUsers(t *testing.T) {
	c, _ := api(t, func(r *http.Request) (int, string) {
		switch r.URL.Path {
		case "/v1/illust/detail":
			switch r.URL.Query().Get("illust_id") {
			case "21":
				return 200, `{"illust":{"id":21,"visible":true,"restrict":0,"total_view":33,"total_bookmarks":22}}`
			case "99":
				return 200, `{"illust":{"id":99,"visible":false,"restrict":0}}`
			default:
				return 404, ""
			}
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
	stats, err := c.FetchStats(t.Context(), "21")
	if err != nil || stats.Bookmarks == nil || *stats.Bookmarks != 22 || stats.Views == nil || *stats.Views != 33 {
		t.Fatalf("stats failed: %+v %v", stats, err)
	}
	if _, err := c.FetchStats(t.Context(), "99"); err != provider.ErrPage {
		t.Fatalf("hidden stats want ErrPage, got %v", err)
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
	for _, rank := range []string{"day", "week", "month", "week_rookie", "week_original", "day_male", "day_female"} {
		q := model.Query{Mode: model.Ranking, Rank: rank, Date: "2026-01-01"}
		app, _ := api(t, func(r *http.Request) (int, string) {
			v := r.URL.Query()
			if r.URL.Path != "/v1/illust/ranking" || v.Get("mode") != rank || v.Get("date") != q.Date {
				t.Error(rank)
			}
			return 200, `{"illusts":[]}`
		})
		if _, err := app.Fetch(t.Context(), q, ""); err != nil {
			t.Fatal(err)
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
