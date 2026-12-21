package testutil

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/download"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/model"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/service"
)

type Transport func(*http.Request) *http.Response

func (f Transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r), nil }

func Response(status int, data string) *http.Response {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(data)), ContentLength: int64(len(data))}
}

func Fixture(t *testing.T) string {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 3, 2))); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

type SourceFunc func(model.Query, string) (model.Batch, error)

func (f SourceFunc) Fetch(_ context.Context, q model.Query, next string) (model.Batch, error) {
	return f(q, next)
}

func Works(n int) model.Batch {
	b := model.Batch{}
	for i := 1; i <= n; i++ {
		b.Works = append(b.Works, model.Work{PID: fmt.Sprint(i), Page: 1, URL: "https://i.pximg.net/test", Title: "图" + fmt.Sprint(i)})
	}
	return b
}

func Fake(t *testing.T, n int) *service.Service {
	t.Helper()
	data := Fixture(t)
	return &service.Service{
		Lolicon:    SourceFunc(func(model.Query, string) (model.Batch, error) { return Works(n), nil }),
		Downloader: download.Downloader{HTTP: &http.Client{Transport: Transport(func(*http.Request) *http.Response { return Response(200, data) })}},
	}
}

func Defaults() service.Options {
	return service.Options{Limit: 5, Timeout: time.Second, Quality: "original"}
}
