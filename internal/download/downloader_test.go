package download_test

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/download"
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
	pic, err := s.Download(t.Context(), w, from, time.Second, limit)
	if err != nil || calls != 2 {
		t.Fatal(err, calls)
	}
	pic.Remove()
	limit--
	if _, err = s.Download(t.Context(), w, from, time.Second, limit); !errors.Is(err, download.ErrTooLarge) || calls != 3 {
		t.Fatal("retried oversized image", err, calls)
	}
}
