package download_test

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/download"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/model"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/provider"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/testutil"
)

func TestDownloadLimitsAndMirrors(t *testing.T) {
	data := testutil.Fixture(t)
	mirrors, err := download.Origins([]string{"https://mirror.example", "https://mirror.example/"})
	if err != nil || len(mirrors) != 1 {
		t.Fatal(err)
	}
	calls := 0
	s := download.Downloader{HTTP: &http.Client{}, Mirrors: mirrors}
	s.HTTP.Transport = testutil.Transport(func(r *http.Request) *http.Response {
		calls++
		if r.URL.Path != "/test" {
			t.Error("changed path")
		}
		if calls == 1 && r.URL.Host == "mirror.example" {
			return testutil.Response(503, "")
		}
		resp := testutil.Response(200, data)
		resp.ContentLength = -1
		return resp
	})
	limit := int64(len(data))
	from := provider.Traits{ImageHosts: []string{"i.pximg.net"}, Mirrored: true}
	w := testutil.Works(1).Works[0]
	w.FallbackURL = "https://i.pximg.net/large"
	pic, err := s.Download(t.Context(), w, from, download.Options{Timeout: time.Second, MaxBytes: limit})
	if err != nil || calls != 2 {
		t.Fatal(err, calls)
	}
	pic.Remove()
	limit--
	if _, err = s.Download(t.Context(), w, from, download.Options{Timeout: time.Second, MaxBytes: limit}); !errors.Is(err, download.ErrTooLarge) || calls != 3 {
		t.Fatal("retried oversized image", err, calls)
	}
	// 原图超限时允许降档到 FallbackURL；尺寸不符时删除临时文件并返回 ErrDimensionMismatch。
	var fallbackHit bool
	s.HTTP.Transport = testutil.Transport(func(r *http.Request) *http.Response {
		if r.URL.Path == "/large" {
			fallbackHit = true
			return testutil.Response(200, data)
		}
		return testutil.Response(200, data+data)
	})
	pic, err = s.Download(t.Context(), w, from, download.Options{Timeout: time.Second, MaxBytes: int64(len(data)), AutoDowngradeOriginal: true})
	if err != nil || !fallbackHit || pic.Work.URL != w.FallbackURL {
		t.Fatal("auto downgrade failed", err, fallbackHit, pic.Work.URL)
	}
	pic.Remove()
	if _, err = s.Download(t.Context(), w, from, download.Options{
		Timeout:   time.Second,
		MaxBytes:  int64(len(data) * 3),
		Selection: model.Selection{Orientation: "portrait"},
	}); !errors.Is(err, download.ErrDimensionMismatch) {
		t.Fatal("expected dimension mismatch", err)
	}
}
