// Package testutil 提供测试使用的模拟图源、HTTP 响应和图片样本。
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
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/provider"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/service"
)

// Transport 用函数模拟 HTTP 响应。
type Transport func(*http.Request) *http.Response

func (f Transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r), nil }

// Response 组成一个 HTTP 响应。
func Response(status int, data string) *http.Response {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(data)), ContentLength: int64(len(data))}
}

// Fixture 返回一张很小的 PNG 图片。
func Fixture(t *testing.T) string {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 3, 2))); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

// FetchFunc 是模拟图源的 Fetch 实现，参数为查询和游标。
type FetchFunc func(model.Query, string) (model.Batch, error)

type source struct {
	traits provider.Traits
	fetch  FetchFunc
}

func (s source) Traits() provider.Traits { return s.traits }

func (s source) Fetch(_ context.Context, q model.Query, cursor string) (model.Batch, error) {
	return s.fetch(q, cursor)
}

// Random 模拟只支持搜索、每次随机返回一批的图源。
func Random(fetch FetchFunc) provider.Provider {
	return source{provider.Traits{ID: "random", Modes: []model.Mode{model.Search}, MaxTerms: 3, ImageHosts: []string{imageHost}, Mirrored: true}, fetch}
}

// Paged 模拟支持全部取图方式、使用游标分页的图源。
func Paged(fetch FetchFunc) provider.Provider {
	return source{provider.Traits{ID: "paged", Modes: []model.Mode{model.Search, model.Artwork, model.Ranking}, Paged: true, ImageHosts: []string{imageHost}}, fetch}
}

const imageHost = "i.pximg.net"

// Works 返回 PID 从 1 到 n 的全年龄作品。
func Works(n int) model.Batch {
	b := model.Batch{}
	for i := 1; i <= n; i++ {
		b.Works = append(b.Works, model.Work{PID: fmt.Sprint(i), Page: 1, URL: "https://" + imageHost + "/test", Title: "图" + fmt.Sprint(i)})
	}
	return b
}

// Fake 返回只有一个随机图源的取图服务，每次给出 n 张作品。
func Fake(t *testing.T, n int) *service.Service {
	t.Helper()
	data := Fixture(t)
	return &service.Service{
		Sources:    []provider.Provider{Random(func(model.Query, string) (model.Batch, error) { return Works(n), nil })},
		Downloader: download.Downloader{HTTP: &http.Client{Transport: Transport(func(*http.Request) *http.Response { return Response(200, data) })}},
	}
}

// Defaults 返回测试使用的取图选项。
func Defaults() service.Options {
	return service.Options{Limit: 5, Timeout: time.Second, Quality: "original"}
}
