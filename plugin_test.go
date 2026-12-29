//go:build !windows || alonabot_integration

package plugin

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/AlonaBot/AlonaBot/plugintest"
	"github.com/AlonaBot/AlonaBot/sdk"
	"github.com/AlonaBot/AlonaBot/sdk/component"
	"github.com/AlonaBot/AlonaBot/sdk/errcode"
	"github.com/AlonaBot/AlonaBot/sdk/message"
	"github.com/AlonaBot/AlonaBot/sdk/tool"

	"github.com/shitianyaa/alonabot-plugin-pixiv/artwork"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/config"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/delivery"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/download"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/gallery"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/model"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/provider"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/provider/lolicon"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/provider/pixiv"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/service"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/testutil"
)

func withService(s *service.Service) *sdk.Plugin {
	return buildPlugin(func(config.Connection) (*service.Service, func(), error) { return s, nil, nil })
}

func TestCommands(t *testing.T) {
	data := testutil.Fixture(t) + strings.Repeat("\x00", 1100<<10)
	hclient := &http.Client{Transport: testutil.Transport(func(r *http.Request) *http.Response {
		if r.URL.Host == "api.lolicon.app" {
			v := r.URL.Query()
			if v.Get("r18") != "0" || v.Get("size") != "original" || v.Get("excludeAI") != "true" {
				t.Error("unsafe Defaults")
			}
			if len(v["tag"]) > 0 && strings.Join(v["tag"], " ") != "初音 白裙" {
				t.Error("lost search terms")
			}
			return testutil.Response(200, `{"data":[{"pid":9,"title":"sky","r18":false,"urls":{"original":"https://i.pximg.net/9.png"}}]}`)
		}
		return testutil.Response(200, data)
	})}
	p := withService(&service.Service{Sources: []provider.Provider{lolicon.Client{HTTP: hclient}}, Downloader: download.Downloader{HTTP: hclient}})
	h := plugintest.New(t).Plugin(p).Config(p, `{"rate_limit_seconds":0}`).Start()
	user := plugintest.User{ID: "alice"}
	for _, cmd := range []string{"/p", "/p 初音 白裙 1", "/p 3"} {
		r := h.Text(plugintest.Group(cmd), user, cmd)
		if len(r.Sends) != 1 || !strings.Contains(r.Sends[0].Text(), "PID 9") {
			t.Fatalf("%s: %+v", cmd, r)
		}
		if len(r.Sends[0].Media) != 1 || !bytes.Equal(r.Sends[0].Media[0].Data, []byte(data)) {
			t.Fatal("media mismatch")
		}
	}
	for _, cmd := range []string{"/pa 12345 2", "/pd 12345 p2", "/p a b c d"} {
		r := h.Text(plugintest.Private("alice"), user, cmd)
		if len(r.Sends) != 1 || !strings.Contains(r.Sends[0].Text(), "Token") {
			t.Errorf("%s: %+v", cmd, r)
		}
	}
}

func TestThreshold(t *testing.T) {
	for _, tc := range []struct {
		n, threshold, count int
		forward             bool
	}{{1, 0, 1, true}, {1, 1, 5, false}, {2, 1, 2, true}, {3, 3, 3, false}, {4, 3, 4, true}} {
		t.Run(fmt.Sprint(tc), func(t *testing.T) {
			s := testutil.Fake(t, tc.n)
			p := withService(s)
			h := plugintest.New(t).Plugin(p).Config(p, fmt.Sprintf(`{"forward_threshold":%d}`, tc.threshold)).Start()
			r := h.Text(plugintest.Group("room"), plugintest.User{ID: "alice"}, fmt.Sprint("/p ", tc.count))
			if tc.forward {
				if len(r.Sends) != 1 || len(r.Sends[0].Chain) == 0 {
					t.Fatalf("expected forward %+v", r)
				}
				f, ok := r.Sends[0].Chain[0].(message.ForwardSegment)
				if !ok || len(f.Items) != tc.n {
					t.Fatalf("wrong nodes %+v", r.Sends[0].Chain)
				}
				for i, it := range f.Items {
					if !strings.Contains(it.Chain.Text(), fmt.Sprintf("PID %d", i+1)) {
						t.Fatal("node order")
					}
				}
			} else if len(r.Sends) != tc.n || !strings.Contains(r.Sends[0].Text(), "PID") {
				t.Fatalf("not direct %+v", r)
			}
		})
	}
}

func TestNoRetryOnUncertainSend(t *testing.T) {
	for _, status := range []message.SendStatus{message.SendUnknown, message.SendPartial} {
		s := testutil.Fake(t, 3)
		p := withService(s)
		h := plugintest.New(t).Plugin(p).Config(p, `{"forward_threshold":5}`).Operations(plugintest.Behavior{Send: func(_ context.Context, c plugintest.Call) (*message.SendResult, *errcode.Error) {
			c.SendResult.Status = status
			return c.SendResult, errcode.Unavailable.New("unconfirmed")
		}}).Start()
		r := h.Text(plugintest.Group("room"), plugintest.User{ID: "u"}, "/p 3")
		imageSends := 0
		for _, sent := range r.Sends {
			if len(sent.Media) > 0 {
				imageSends++
			}
		}
		if imageSends != 1 {
			t.Fatalf("status=%v unexpected image sends=%d total=%d", status, imageSends, len(r.Sends))
		}
		if status == message.SendUnknown {
			if len(r.Sends) != 2 || !strings.Contains(r.Sends[1].Text(), "未确认") {
				t.Fatalf("expected unconfirmed notice, got %+v", r.Sends)
			}
		} else if len(r.Sends) != 1 {
			t.Fatalf("unexpected sends on partial accept: %d", len(r.Sends))
		}
		again := h.Text(plugintest.Group("room"), plugintest.User{ID: "other"}, "/p 1")
		if len(again.Sends) == 0 || !strings.Contains(again.Sends[0].Text(), "PID 2") {
			t.Error("unattempted tail was not released")
		}
	}
}

func TestProfileIsolation(t *testing.T) {
	p := New()
	plugintest.New(t).Plugin(p).Config(p, `{"global_safety_terms":["禁止"],"global_blacklisted_illust_ids":["0042"]}`).Start()
	base := p.Config()
	global, err := config.ReadGlobal(base)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, raw        string
		limit, threshold int
		adult, extra     bool
	}{
		{"groupA", `{"max_count":2,"forward_threshold":0,"custom_terms":["夏日"]}`, 2, 0, false, true},
		{"groupB", `{"allow_r18":true,"max_count":7}`, 7, 1, true, false},
		{"private", `{}`, 5, 1, false, false}} {
		var m map[string]json.RawMessage
		if err := json.Unmarshal([]byte(tc.raw), &m); err != nil {
			t.Fatal(err)
		}
		v, err := base.WithOverrides(m)
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := global.Resolve(v)
		if err != nil || cfg.Search.Limit != tc.limit || cfg.Threshold != tc.threshold || cfg.Search.Adult != tc.adult || cfg.Search.Terms["夏日"] != tc.extra || !cfg.Search.Terms["禁止"] || !cfg.Search.Blocked["42"] {
			t.Errorf("profile %s: %v", tc.name, err)
		}
	}
	if _, err := base.WithOverrides(map[string]json.RawMessage{"global_safety_terms": json.RawMessage("[]")}); err == nil {
		t.Error("global override")
	}
	invalid, err := base.WithOverrides(map[string]json.RawMessage{"custom_blacklisted_illust_ids": json.RawMessage(`["invalid"]`)})
	if err != nil {
		t.Fatal(err)
	}
	g := gallery.Gallery{Config: global, Service: testutil.Fake(t, 0)}
	if _, err := g.FetchArtwork(t.Context(), invalid, artwork.Request{}); errcode.Of(err) != errcode.FailedPrecondition {
		t.Errorf("invalid profile: %v", err)
	}
	if _, err := g.FetchArtwork(t.Context(), base, artwork.Request{}); errcode.Of(err) != errcode.NotFound {
		t.Errorf("no match: %v", err)
	}
}

func TestProductionEntry(t *testing.T) {
	p := New()
	h := plugintest.New(t).Plugin(p).Start()
	h.Text(plugintest.Private("test"), plugintest.User{ID: "test"}, "/pa 12345").RequireReply(t, "此功能需要配置 Pixiv Token。")
}

func TestWithoutCaption(t *testing.T) {
	s := testutil.Fake(t, 1)
	p := withService(s)
	h := plugintest.New(t).Plugin(p).Config(p, `{"show_artwork_info":false}`).Start()
	result := h.Text(plugintest.Private("test"), plugintest.User{ID: "test"}, "/p")
	if len(result.Sends) != 1 || result.Sends[0].Text() != "" || len(result.Sends[0].Media) != 1 {
		t.Fatal("expected image without caption")
	}
}

func TestUploadFailureAndCleanup(t *testing.T) {
	s := testutil.Fake(t, 2)
	q := model.Query{Mode: model.Search, Count: 2, Page: 1}
	cfg := testutil.Defaults()

	pics, err := s.Collect(t.Context(), q, cfg)
	if err != nil || len(pics) != 2 {
		t.Fatal(err)
	}
	defer pics[1].Remove()
	pics[0].Remove()
	p := sdk.NewPlugin(component.FromFS(files))
	for _, path := range []string{"p"} {
		p.Command(path).Description("Check upload").Handle(func(c *sdk.CommandContext) error {
			if _, err := delivery.Send(c, pics, 2, delivery.Options{MaxCount: cfg.Limit, ForwardThreshold: 1, ShowInfo: true}); err != nil {
				return c.Reply(err.Error())
			}
			return nil
		})
	}
	h := plugintest.New(t).Plugin(p).Start()
	chat, user := plugintest.Private("u"), plugintest.User{ID: "u"}
	r := h.Text(chat, user, "/p")
	if len(r.Sends) != 1 || !strings.Contains(r.Sends[0].Text(), "PID 2") || !strings.Contains(r.Sends[0].Text(), "仅有 1") {
		t.Fatal("failed upload affected threshold")
	}
	pics[1].Remove()
	h.Text(chat, user, "/p").RequireReply(t, "媒体上传失败，请检查容量和媒体配置。")
}

func TestProxySelection(t *testing.T) {
	for _, tc := range []struct {
		settings string
		enabled  bool
	}{
		{`{"network_proxy_url":"http://localhost:10808","network_proxy_mode":"Lolicon API 不走代理"}`, false},
		{`{"network_proxy":true,"network_proxy_url":"http://localhost:10808","network_proxy_mode":"Lolicon API 不走代理"}`, true},
	} {
		var got config.Connection
		p := buildPlugin(func(c config.Connection) (*service.Service, func(), error) {
			got = c
			return &service.Service{}, nil, nil
		})
		plugintest.New(t).Plugin(p).Config(p, tc.settings).Start()
		if (got.Proxy != "") != tc.enabled || got.DirectLoliconAPI != tc.enabled {
			t.Errorf("代理设置未生效：enabled=%v", tc.enabled)
		}
	}
}

func TestToolDelivery(t *testing.T) {
	s := testutil.Fake(t, 1)
	s.Sources = append(s.Sources, testutil.Paged(func(q model.Query, _ string) (model.Batch, error) {
		b := testutil.Works(1)
		b.Works[0].PID, b.Works[0].Page = q.PID, q.Page
		return b, nil
	}))
	s.Sources = append(s.Sources, &pixiv.Client{Refresh: "synthetic", HTTP: &http.Client{Transport: testutil.Transport(func(r *http.Request) *http.Response {
		if r.URL.Host == "oauth.secure.pixiv.net" {
			return testutil.Response(200, `{"access_token":"synthetic","expires_in":3600}`)
		}
		if r.URL.Path != "/v1/search/user" || r.URL.Query().Get("word") != "sky" {
			t.Error("lost original user query")
		}
		if r.URL.Query().Get("offset") == "2" {
			return testutil.Response(200, `{"user_previews":[{"user":{"id":3}}]}`)
		}
		return testutil.Response(200, `{"user_previews":[{"user":{"id":1}},{"user":{"id":2}}],"next_url":"https://app-api.pixiv.net/v1/search/user?offset=2"}`)
	})}})
	p := withService(s)
	p.Command("probe").Description("检查工具回执").Handle(func(c *sdk.CommandContext) error {
		for _, tc := range []struct {
			tool, input string
			stop        bool
			want        string
		}{
			{"image", `{"targets":[{"artwork":"9"},{"artwork":"9"},{"artwork":"9","page":2}]}`, true, `"page":2`},
			{"artworks", `{"mode":"recent"}`, false, `"pid":"9"`},
			{"image", `{"artwork_id":"2","continue_reply":true}`, false, `"pid":"2"`},
			{"image", `{"count":2}`, false, `"partial":true`},
			{"context", `{}`, false, `"max_count":5`},
		} {
			result, err := tool.Invoke(c, "alonabot-plugin-pixiv/get_pixiv_"+tc.tool, json.RawMessage(tc.input))
			if err != nil || result.Terminate != tc.stop || !strings.Contains(string(result.Content), tc.want) {
				t.Errorf("tool %s termination=%t content=%s err=%v", tc.tool, result.Terminate, result.Content, err)
			}
		}
		args := json.RawMessage(`{"word":"sky","limit":1}`)
		for _, want := range []string{"1", "2", "3"} {
			res, err := tool.Invoke(c, "alonabot-plugin-pixiv/get_pixiv_users", args)
			var page struct {
				Users []model.User `json:"users"`
				Next  string       `json:"next_cursor"`
			}
			if err != nil || res.Terminate || json.Unmarshal(res.Content, &page) != nil || len(page.Users) != 1 || page.Users[0].ID != want || (page.Next == "") != (want == "3") {
				t.Errorf("user page %s: %v %s", want, err, res.Content)
				break
			}
			args, _ = json.Marshal(map[string]string{"cursor": page.Next})
		}
		return nil
	})
	h := plugintest.New(t).Plugin(p).Start()
	page := h.Text(plugintest.Private("reader"), plugintest.User{ID: "reader"}, "/pd 152606185 p2")
	if len(page.Sends) != 1 || len(page.Sends[0].Media) != 1 || !strings.Contains(page.Sends[0].Text(), "PID 152606185 · 第 2 页") {
		t.Error("expected exactly the requested artwork page")
	}
	r := h.Text(plugintest.Private("u"), plugintest.User{ID: "u"}, "/probe")
	if len(r.Sends) != 4 {
		t.Errorf("expected four images, got %d", len(r.Sends))
	}
}
