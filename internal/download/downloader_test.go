package download_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/gif"
	"image/jpeg"
	"net/http"
	"os"
	"path/filepath"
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
	// 原图超限或下载失败时允许降档到 FallbackURL；尺寸不符时删除临时文件并返回 ErrDimensionMismatch。
	var fallbackHit bool
	s.HTTP.Transport = testutil.Transport(func(r *http.Request) *http.Response {
		if ua := r.Header.Get("User-Agent"); ua == "" || ua == "Go-http-client/1.1" {
			t.Errorf("unexpected User-Agent: %q", ua)
		}
		if r.URL.Path == "/large" {
			fallbackHit = true
			return testutil.Response(200, data)
		}
		return testutil.Response(200, data+data)
	})
	pic, err = s.Download(t.Context(), w, from, download.Options{Timeout: time.Second, MaxBytes: int64(len(data)), AutoDowngradeOriginal: true})
	if err != nil || !fallbackHit || pic.Work.URL != w.FallbackURL {
		t.Fatal("auto downgrade on oversize failed", err, fallbackHit, pic.Work.URL)
	}
	pic.Remove()
	fallbackHit = false
	s.HTTP.Transport = testutil.Transport(func(r *http.Request) *http.Response {
		if r.URL.Path == "/large" {
			fallbackHit = true
			return testutil.Response(200, data)
		}
		return testutil.Response(404, "")
	})
	pic, err = s.Download(t.Context(), w, from, download.Options{Timeout: time.Second, MaxBytes: int64(len(data) * 3), AutoDowngradeOriginal: true})
	if err != nil || !fallbackHit || pic.Work.URL != w.FallbackURL {
		t.Fatal("auto downgrade on 404 failed", err, fallbackHit, pic.Work.URL)
	}
	pic.Remove()
	s.HTTP.Transport = testutil.Transport(func(r *http.Request) *http.Response {
		return testutil.Response(200, data+data)
	})
	if _, err = s.Download(t.Context(), w, from, download.Options{
		Timeout:   time.Second,
		MaxBytes:  int64(len(data) * 3),
		Selection: model.Selection{Orientation: "portrait"},
	}); !errors.Is(err, download.ErrDimensionMismatch) {
		t.Fatal("expected dimension mismatch", err)
	}
}

func TestImageHeadersAndCleanup(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "missing-tmp")
	for _, key := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(key, dir)
	}
	var jpg, g bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 3, 2))
	if err := jpeg.Encode(&jpg, img, nil); err != nil {
		t.Fatal(err)
	}
	if err := gif.Encode(&g, img, nil); err != nil {
		t.Fatal(err)
	}
	webp := func(kind string, body []byte) string {
		n := len(body)
		if n%2 != 0 {
			body = append(body, 0)
		}
		head := []byte("RIFF....WEBP" + kind + "....")
		binary.LittleEndian.PutUint32(head[4:], uint32(12+len(body)))
		binary.LittleEndian.PutUint32(head[16:], uint32(n))
		return string(append(head, body...))
	}
	vp8x := webp("VP8X", []byte{0, 0, 0, 0, 255, 1, 0, 255, 3, 0})
	from := provider.Traits{ImageHosts: []string{"i.pximg.net"}}
	for _, tc := range []struct {
		name, data string
		w, h       int
	}{
		{"jpeg", jpg.String(), 3, 2}, {"gif", g.String(), 3, 2}, {"png", testutil.Fixture(t), 3, 2},
		{"vp8", webp("VP8 ", []byte{0, 0, 0, 0x9d, 1, 0x2a, 3, 0, 2, 0}), 3, 2},
		{"vp8l", webp("VP8L", []byte{0x2f, 2, 64, 0, 0}), 3, 2},
		{"vp8x", vp8x, 512, 1024}, {"short", vp8x[:29], 0, 0},
		{"version", webp("VP8L", []byte{0x2f, 2, 64, 0, 32}), 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := download.Downloader{HTTP: &http.Client{Transport: testutil.Transport(func(*http.Request) *http.Response { return testutil.Response(200, tc.data) })}}
			pic, err := d.Download(t.Context(), testutil.Works(1).Works[0], from, download.Options{Timeout: time.Second, Selection: model.Selection{MinWidth: 1}})
			if tc.w == 0 {
				if err == nil || errors.Is(err, download.ErrDimensionMismatch) {
					t.Fatalf("invalid header: %v", err)
				}
			} else {
				defer pic.Remove()
				if err != nil || pic.Work.Width != tc.w || pic.Work.Height != tc.h {
					t.Fatal(pic.Work.Width, pic.Work.Height, err)
				}
			}
		})
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
		t.Fatal("temporary files", files, err)
	}
	customDir := filepath.Join(t.TempDir(), "plugin-data", "tmp")
	d := download.Downloader{
		HTTP:    &http.Client{Transport: testutil.Transport(func(*http.Request) *http.Response { return testutil.Response(200, testutil.Fixture(t)) })},
		TempDir: func() string { return customDir },
	}
	pic, err := d.Download(t.Context(), testutil.Works(1).Works[0], from, download.Options{Timeout: time.Second})
	if err != nil {
		t.Fatal("custom temp dir download failed:", err)
	}
	if filepath.Dir(pic.Path) != customDir {
		pic.Remove()
		t.Fatalf("expected file in %q, got %q", customDir, pic.Path)
	}
	pic.Remove()
}

func TestDownloadBoundaries(t *testing.T) {
	w := testutil.Works(1).Works[0]
	from := provider.Traits{ImageHosts: []string{"i.pximg.net"}}
	for _, redirect := range []bool{true, false} {
		calls := 0
		d := download.Downloader{HTTP: &http.Client{Transport: testutil.Transport(func(r *http.Request) *http.Response {
			calls++
			if redirect {
				resp := testutil.Response(302, "")
				resp.Header = http.Header{"Location": {"https://other.example/redirect"}}
				return resp
			}
			resp := testutil.Response(200, "")
			resp.ContentLength = (128 << 20) + 1
			return resp
		})}}
		w.FallbackURL = "https://other.example/large"
		_, err := d.Download(t.Context(), w, from, download.Options{Timeout: time.Second, MaxBytes: 256 << 20, AutoDowngradeOriginal: true})
		if err == nil || calls != 1 {
			t.Fatal("unexpected requests", calls, err)
		}
		if !redirect {
			_, err = d.Download(t.Context(), w, from, download.Options{Timeout: time.Second, MaxBytes: 256 << 20})
			if !errors.Is(err, download.ErrTooLarge) {
				t.Fatal("hard limit", err)
			}
		}
	}
}
