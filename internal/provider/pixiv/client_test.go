package pixiv

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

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
}
