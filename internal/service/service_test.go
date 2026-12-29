package service_test

import (
	"context"
	"errors"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/service"
	"net/http"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/download"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/model"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/provider"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/testutil"
)

func TestSourceCommitAndCleanup(t *testing.T) {
	for _, mode := range []string{"empty", "failure", "filtered", "partial", "more", "blockedDownload"} {
		t.Run(mode, func(t *testing.T) {
			s := testutil.Fake(t, 0)
			first, backup := 0, 0
			random := testutil.Random(func(q model.Query, _ string) (model.Batch, error) {
				first++
				if q.Tag != "初音 白裙" {
					t.Error(q.Tag)
				}
				b := testutil.Works(1)
				switch mode {
				case "empty":
					return model.Batch{}, nil
				case "failure":
					return model.Batch{}, provider.ErrAPI
				case "filtered":
					b.Works[0].Rating = 1
				case "blockedDownload":
					b.Works[0].URL = "https://localhost/test"
				case "more":
					if first > 1 {
						b = testutil.Works(2)
					}
				}
				return b, nil
			})
			paged := testutil.Paged(func(model.Query, string) (model.Batch, error) { backup++; return testutil.Works(2), nil })
			s.Sources = []provider.Provider{random, paged}
			q := model.Query{Mode: model.Search, Tag: "初音 白裙", Count: 2, Page: 1}
			pics, err := s.Collect(t.Context(), q, testutil.Defaults())
			want := 2
			switch mode {
			case "empty", "failure":
				if backup != 1 {
					t.Error("expected fallback")
				}
			default:
				if backup != 0 {
					t.Error("switched sources")
				}
			}
			if mode == "filtered" || mode == "blockedDownload" {
				want = 0
			}
			if mode == "partial" {
				want = 1
			}
			if len(pics) != want || first > 3 || (err != nil) != (want == 0) {
				t.Errorf("got %d first=%d err=%v", len(pics), first, err)
			}
			for _, pic := range pics {
				pic.Remove()
				if _, e := os.Stat(pic.Path); !os.IsNotExist(e) {
					t.Error("leftover image")
				}
			}
		})
	}
}

func TestRankingPaginationAndCancellation(t *testing.T) {
	s := testutil.Fake(t, 0)
	calls := 0
	s.Sources = append(s.Sources, testutil.Paged(func(q model.Query, next string) (model.Batch, error) {
		calls++
		b := testutil.Works(4)
		b.Next = "offset=2"
		if next == "" {
			b.Works[0].Rating = 1
			b.Works = b.Works[:2]
		} else {
			b.Works = b.Works[1:]
		}
		return b, nil
	}))
	q := model.Query{Mode: model.Ranking, Rank: "week", Count: 5, Page: 1}
	pics, err := s.Collect(t.Context(), q, testutil.Defaults())
	for _, p := range pics {
		defer p.Remove()
	}
	if err != nil || calls != 2 || len(pics) != 3 || pics[0].Work.PID != "2" || pics[2].Work.PID != "4" {
		t.Fatal(err, calls, pics)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err = s.Collect(ctx, q, testutil.Defaults()); err == nil || calls != 2 {
		t.Fatal("cancel")
	}
}

func TestStopsAfterEnoughResults(t *testing.T) {
	for _, mode := range []model.Mode{model.Search, model.Ranking, model.Artwork} {
		t.Run(string(mode), func(t *testing.T) {
			s := testutil.Fake(t, 0)
			calls := 0
			s.Sources = []provider.Provider{testutil.Paged(func(model.Query, string) (model.Batch, error) {
				calls++
				b := testutil.Works(1)
				b.Next = "offset=30"
				return b, nil
			})}
			pics, err := s.Collect(t.Context(), model.Query{Mode: mode, Count: 1, Page: 1}, testutil.Defaults())
			for _, pic := range pics {
				defer pic.Remove()
			}
			if err != nil || len(pics) != 1 || calls != 1 {
				t.Fatalf("got %d pictures after %d calls: %v", len(pics), calls, err)
			}
		})
	}
}

func TestEmptyPageWithCursorCommitsToSource(t *testing.T) {
	s := testutil.Fake(t, 0)
	cfg := testutil.Defaults()
	cfg.Preferred = "paged"
	s.Sources = []provider.Provider{
		testutil.Random(func(model.Query, string) (model.Batch, error) {
			t.Fatal("unexpected fallback")
			return model.Batch{}, nil
		}),
		testutil.Paged(func(q model.Query, cursor string) (model.Batch, error) {
			if cursor == "" {
				return model.Batch{Next: "offset=30"}, nil
			}
			if cursor != "offset=30" {
				t.Fatal(cursor)
			}
			return testutil.Works(1), nil
		}),
	}
	pics, err := s.Collect(t.Context(), model.Query{Mode: model.Search, Count: 1, Page: 1}, cfg)
	for _, pic := range pics {
		defer pic.Remove()
	}
	if err != nil || len(pics) != 1 {
		t.Fatal(err, len(pics))
	}
}

// 同一会话十分钟内不重复，指定作品除外。下载失败和已放弃的作品可以再次选中。
func TestRecentWorks(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := testutil.Fake(t, 2)
		s.Sources = append(s.Sources, testutil.Paged(func(model.Query, string) (model.Batch, error) { return testutil.Works(2), nil }))
		collect := func(session string, mode model.Mode, count int) string {
			cfg := testutil.Defaults()
			cfg.Session = session
			pics, _ := s.Collect(t.Context(), model.Query{Mode: mode, Count: count, Page: 1}, cfg)
			var ids string
			for _, pic := range pics {
				pic.Remove()
				s.Finish(session, pic.Work, mode != model.Ranking)
				ids += pic.Work.PID
			}
			return ids
		}
		expect := func(got, want string) {
			t.Helper()
			if got != want {
				t.Fatalf("got %q, want %q", got, want)
			}
		}
		working := s.Downloader
		s.Downloader = download.Downloader{HTTP: &http.Client{Transport: testutil.Transport(func(*http.Request) *http.Response {
			return testutil.Response(404, "")
		})}}
		expect(collect("a", model.Search, 1), "")
		s.Downloader = working

		expect(collect("a", model.Search, 1), "1")
		expect(collect("a", model.Ranking, 2), "2")
		expect(collect("a", model.Search, 1), "2")
		s.Downloader = download.Downloader{HTTP: &http.Client{Transport: testutil.Transport(func(*http.Request) *http.Response { return testutil.Response(404, "") })}}
		expect(collect("a", model.Artwork, 1), "")
		s.Downloader = working
		expect(collect("a", model.Search, 1), "")
		expect(collect("a", model.Artwork, 1), "1")
		expect(collect("b", model.Search, 1), "1")
		expect(collect("a", model.Search, 2), "")
		time.Sleep(10 * time.Minute)
		expect(collect("a", model.Search, 2), "12")
	})
}

type stubAuthorProvider struct {
	traits provider.Traits
	fetch  func(model.Query, string) (model.Batch, error)
}

func (p stubAuthorProvider) Traits() provider.Traits { return p.traits }
func (p stubAuthorProvider) Fetch(_ context.Context, q model.Query, cursor string) (model.Batch, error) {
	return p.fetch(q, cursor)
}

func TestAuthorSeedAndAuthRequired(t *testing.T) {
	s := testutil.Fake(t, 0)
	s.Sources = []provider.Provider{stubAuthorProvider{
		traits: provider.Traits{ID: "pixiv", Modes: []model.Mode{model.Artwork, model.Author}, Paged: true, ImageHosts: []string{"i.pximg.net"}},
		fetch: func(q model.Query, cursor string) (model.Batch, error) {
			if q.Mode == model.Artwork && q.PID == "99" {
				return model.Batch{}, provider.ErrAuthRequired
			}
			if q.Mode == model.Artwork {
				return model.Batch{Works: []model.Work{{PID: "10", AuthorID: "7", Page: q.Page, Pages: 2, URL: "https://i.pximg.net/test", Tags: []string{"sky", "girl"}}, {PID: "10", AuthorID: "7", Page: 2, Pages: 2, URL: "https://i.pximg.net/test"}}}, nil
			}
			if q.AuthorID != "7" {
				t.Errorf("unexpected author id %q", q.AuthorID)
			}
			if cursor != "" && cursor != "next" {
				t.Error(cursor)
			}
			return model.Batch{Next: "next", Works: []model.Work{
				{PID: "10", AuthorID: "7", Page: 1, URL: "https://i.pximg.net/test", Tags: []string{"sky", "girl"}},
				{PID: "20", AuthorID: "7", Page: 1, URL: "https://i.pximg.net/test", Tags: []string{"girl"}},
				{PID: "30", AuthorID: "7", Page: 1, URL: "https://i.pximg.net/test", Tags: []string{"sky"}},
			}}, nil
		},
	}}
	if _, err := s.Collect(t.Context(), model.Query{Mode: model.Artwork, PID: "99", Page: 1, Count: 1}, testutil.Defaults()); !errors.Is(err, provider.ErrAuthRequired) {
		t.Fatalf("expected ErrAuthRequired, got %v", err)
	}
	if _, err := s.Collect(t.Context(), model.Query{Mode: model.Search, Tag: "sky", Sort: "date_asc", Count: 1}, testutil.Defaults()); !errors.Is(err, provider.ErrAuthRequired) {
		t.Fatalf("expected ErrAuthRequired for advanced search, got %v", err)
	}
	pics, err := s.Collect(t.Context(), model.Query{Mode: model.Author, SeedPID: "10", SeedPage: 1, PreferSameArtworkPages: true, Count: 2}, testutil.Defaults())
	for _, pic := range pics {
		defer pic.Remove()
	}
	if err != nil || len(pics) != 2 || pics[0].Work.PID != "10" || pics[0].Work.Page != 2 || pics[1].Work.PID != "30" {
		t.Fatalf("unexpected author seed order: %+v %v", pics, err)
	}
	var cur service.BrowseCursor
	q := model.Query{Mode: model.Author, SeedPID: "10", PreferSameArtworkPages: true}
	for i := range 2 {
		got, err := s.Browse(t.Context(), q, &cur, testutil.Defaults())
		if err != nil || len(got) != 3-i || got[1-i].PID != "30" || (cur.Next == "") != (i == 1) {
			t.Fatal(i, got, cur.Next, err)
		}
	}
}

func TestDownloadAttemptLimit(t *testing.T) {
	s := testutil.Fake(t, 0)
	calls := 0
	// 尝试数达到 maxAttempts（20）且全部下载失败时，必须返回错误而非 (nil, nil)。
	s.Sources = []provider.Provider{testutil.Random(func(model.Query, string) (model.Batch, error) {
		return testutil.Works(25), nil
	})}
	s.Downloader = download.Downloader{HTTP: &http.Client{Transport: testutil.Transport(func(*http.Request) *http.Response {
		calls++
		return testutil.Response(404, "")
	})}}
	if got, err := s.Collect(t.Context(), model.Query{Mode: model.Search, Count: 1}, testutil.Defaults()); err == nil || len(got) != 0 || calls != 20 {
		t.Fatalf("expected download error at maxAttempts, got len=%d err=%v", len(got), err)
	}
}

func TestConcurrentPicks(t *testing.T) {
	s := testutil.Fake(t, 1)
	cfg := testutil.Defaults()
	cfg.Session = "room"
	var wg sync.WaitGroup
	var winners atomic.Int32
	for range 16 {
		wg.Go(func() {
			pics, err := s.Collect(t.Context(), model.Query{Mode: model.Search, Count: 1}, cfg)
			if err != nil {
				return
			}
			for _, pic := range pics {
				winners.Add(1)
				s.Finish(cfg.Session, pic.Work, true)
				pic.Remove()
			}
		})
	}
	wg.Wait()
	if winners.Load() != 1 {
		t.Fatal("claimed", winners.Load())
	}
}
