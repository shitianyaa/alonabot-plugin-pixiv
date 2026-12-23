package service_test

import (
	"context"
	"net/http"
	"os"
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
			s.Lolicon = testutil.SourceFunc(func(q model.Query, _ string) (model.Batch, error) {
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
			s.Pixiv = testutil.SourceFunc(func(q model.Query, _ string) (model.Batch, error) { backup++; return testutil.Works(2), nil })
			q := model.Query{Command: "p", Tag: "初音 白裙", Count: 2, Page: 1}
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
	s.Pixiv = testutil.SourceFunc(func(q model.Query, next string) (model.Batch, error) {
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
	})
	q := model.Query{Command: "pr", Rank: "week", Count: 5, Page: 1}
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
	for _, cmd := range []string{"p", "pr", "pd"} {
		t.Run(cmd, func(t *testing.T) {
			s := testutil.Fake(t, 0)
			calls := 0
			src := testutil.SourceFunc(func(q model.Query, cursor string) (model.Batch, error) {
				calls++
				b := testutil.Works(1)
				b.Next = "offset=30"
				return b, nil
			})
			s.Lolicon, s.Pixiv = src, src
			pics, err := s.Collect(t.Context(), model.Query{Command: cmd, Count: 1, Page: 1}, testutil.Defaults())
			for _, pic := range pics {
				defer pic.Remove()
			}
			if err != nil || len(pics) != 1 || calls != 1 {
				t.Fatalf("got %d pictures after %d calls: %v", len(pics), calls, err)
			}
		})
	}
}

func TestEmptyCursorPageCommitsToPixiv(t *testing.T) {
	s := testutil.Fake(t, 0)
	cfg := testutil.Defaults()
	cfg.PixivFirst = true
	s.Lolicon = testutil.SourceFunc(func(model.Query, string) (model.Batch, error) {
		t.Fatal("unexpected fallback")
		return model.Batch{}, nil
	})
	s.Pixiv = testutil.SourceFunc(func(q model.Query, cursor string) (model.Batch, error) {
		if cursor == "" {
			return model.Batch{Next: "offset=30"}, nil
		}
		if cursor != "offset=30" {
			t.Fatal(cursor)
		}
		return testutil.Works(1), nil
	})
	pics, err := s.Collect(t.Context(), model.Query{Command: "p", Count: 1, Page: 1}, cfg)
	for _, pic := range pics {
		defer pic.Remove()
	}
	if err != nil || len(pics) != 1 {
		t.Fatal(err, len(pics))
	}
}

// A chat gets no repeats for ten minutes, except for an artwork requested by ID.
// Failed downloads and released works stay available.
func TestRecentWorks(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := testutil.Fake(t, 2)
		s.Pixiv = s.Lolicon
		collect := func(session, command string, count int) string {
			cfg := testutil.Defaults()
			cfg.Session = session
			pics, _ := s.Collect(t.Context(), model.Query{Command: command, Count: count, Page: 1}, cfg)
			var ids string
			for _, pic := range pics {
				pic.Remove()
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
		expect(collect("a", "p", 1), "")
		s.Downloader = working

		expect(collect("a", "p", 1), "1")
		expect(collect("a", "pr", 2), "2")
		expect(collect("a", "p", 1), "")
		expect(collect("a", "pd", 1), "1")
		expect(collect("b", "p", 1), "1")
		s.Release("a", testutil.Works(2).Works[1])
		expect(collect("a", "p", 2), "2")
		time.Sleep(10 * time.Minute)
		expect(collect("a", "p", 2), "12")
	})
}
