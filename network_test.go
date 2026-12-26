package plugin

import (
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/config"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/provider/lolicon"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/provider/pixiv"
)

func TestNetworkRouting(t *testing.T) {
	var direct, proxied atomic.Int32
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { direct.Add(1); w.WriteHeader(200) }))
	defer origin.Close()
	reject := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { proxied.Add(1); w.WriteHeader(502) }))
	defer reject.Close()
	proxy := reject.URL
	for _, tc := range []struct {
		enabled bool
		proxy   string
		skip    bool
		direct  int32
	}{{false, proxy, false, 3}, {true, proxy, false, 0}, {true, proxy, true, 1}} {
		direct.Store(0)
		proxied.Store(0)
		s, closeClients, err := newService(config.Connection{ProxyEnabled: tc.enabled, Proxy: tc.proxy, DirectLoliconAPI: tc.skip, PixivToken: "test"})
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range []*http.Client{s.Sources[0].(lolicon.Client).HTTP, s.Sources[1].(*pixiv.Client).HTTP, s.Downloader.HTTP} {
			resp, err := c.Get(origin.URL)
			if err != nil {
				t.Fatal(err)
			}
			io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
		}
		closeClients()
		if direct.Load() != tc.direct || proxied.Load() != 3-tc.direct {
			t.Errorf("enabled=%v skip=%v direct=%d proxy=%d", tc.enabled, tc.skip, direct.Load(), proxied.Load())
		}
	}
	if _, _, err := newService(config.Connection{ProxyEnabled: true}); err == nil {
		t.Fatal("expected error when proxy enabled with empty URL")
	}
}
