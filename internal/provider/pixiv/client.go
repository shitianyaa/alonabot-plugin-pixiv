// Package pixiv 使用 Pixiv 移动端接口搜索作品、读取指定作品和浏览榜单，需要用户提供刷新令牌。
package pixiv

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"sync"
	"time"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/model"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/network"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/provider"
)

// base 是移动端接口地址，agent 是对应的客户端标识。
const base = "https://app-api.pixiv.net/v1/"
const agent = "PixivIOSApp/7.13.3 (iOS 14.6; iPhone13,2)"

// Client 访问 Pixiv，可以并发使用。访问令牌在首次请求时取得，过期后自动更新。
type Client struct {
	HTTP    *http.Client
	Refresh string // 刷新令牌，为空时图源不可用。

	mu     sync.Mutex // 保护下面的字段，并避免同时更新令牌。
	access string
	expiry time.Time
}

// Traits 声明 Pixiv 支持全部取图方式。没有刷新令牌时不支持任何方式，但仍能重新下载以前的作品。
func (c *Client) Traits() provider.Traits {
	t := provider.Traits{ID: "pixiv", Paged: true, ImageHosts: []string{"i.pximg.net"}, Referer: "https://www.pixiv.net/"}
	if c.Refresh != "" {
		t.Modes = []model.Mode{model.Search, model.Artwork, model.Ranking}
	}
	return t
}

// get 请求 endpoint 并解析到 dst。令牌被拒绝时更新一次再试。
func (c *Client) get(ctx context.Context, endpoint string, dst any) error {
	rejected := ""
	for range 2 {
		t, err := c.token(ctx, rejected)
		if err != nil {
			return err
		}
		req, err := http.NewRequestWithContext(ctx, "GET", endpoint, nil)
		if err != nil {
			return provider.ErrAPI
		}
		req.Header.Set("Authorization", "Bearer "+t)
		req.Header.Set("User-Agent", agent)
		req.Header.Set("App-OS", "ios")
		req.Header.Set("App-OS-Version", "14.6")
		req.Header.Set("Accept-Language", "zh-CN")
		resp, err := c.HTTP.Do(req)
		if err != nil {
			return provider.ErrAPI
		}
		if resp.StatusCode == 401 {
			resp.Body.Close()
			rejected = t
			continue
		}
		if network.JSON(resp, dst) != nil {
			return provider.ErrAPI
		}
		return nil
	}
	return provider.ErrAuth
}

// arrayKey 匹配推荐接口用来排除已看作品的数组参数。
var arrayKey = regexp.MustCompile(`^(viewed|bookmark_illust_ids)(\[[0-9]*\])?$`)

// continuation 从上游给出的下一页地址中取出翻页参数，地址不可信时返回空。
// 不直接访问该地址，也不让它改变原来的搜索条件。
func continuation(raw, path string) string {
	u, e := url.Parse(raw)
	if e != nil || u.Scheme != "https" || u.Host != "app-api.pixiv.net" || u.User != nil || u.Path != "/v1/"+path || u.Fragment != "" {
		return ""
	}
	out := url.Values{}
	for k, vs := range u.Query() {
		if k == "offset" {
			if len(vs) != 1 {
				return ""
			}
			n, err := strconv.ParseUint(vs[0], 10, 32)
			if err != nil {
				return ""
			}
			out.Set(k, strconv.FormatUint(n, 10))
		} else if path == "illust/recommended" {
			for _, v := range vs {
				switch {
				case arrayKey.MatchString(k), k == "max_bookmark_id_for_recommend", k == "min_bookmark_id_for_recent_illust":
					if _, err := strconv.ParseUint(v, 10, 64); err != nil {
						return ""
					}
					out.Add(k, v)
				case k == "include_ranking_label", k == "include_ranking_illusts", k == "include_privacy_policy":
					if v == "true" || v == "false" || v == "1" || v == "0" {
						out.Set(k, v)
					}
				}
			}
		}
	}
	return out.Encode()
}

// Fetch 按 q.Mode 请求搜索、推荐、作品详情或榜单。没有关键词的搜索使用推荐接口。
func (c *Client) Fetch(ctx context.Context, q model.Query, cursor string) (model.Batch, error) {
	var b model.Batch
	params := url.Values{"filter": {"for_ios"}}
	path := "illust/recommended"
	switch {
	case q.Mode == model.Artwork:
		path = "illust/detail"
		params.Set("illust_id", q.PID)
	case q.Mode == model.Ranking:
		path = "illust/ranking"
		params.Set("mode", q.Rank)
	case q.Tag != "":
		path = "search/illust"
		params.Set("word", q.Tag)
		params.Set("search_target", "partial_match_for_tags")
		params.Set("sort", "date_desc")
	default:
		params.Set("content_type", "illust")
	}
	if cursor != "" {
		values, err := url.ParseQuery(cursor)
		if err != nil {
			return b, provider.ErrAPI
		}
		for k, vals := range values {
			params[k] = vals
		}
	}
	var data struct {
		Illust  work
		Illusts []work
		Next    string `json:"next_url"`
	}
	if err := c.get(ctx, base+path+"?"+params.Encode(), &data); err != nil {
		return b, err
	}
	if q.Mode == model.Artwork {
		x := data.Illust.normalize(q)
		if x.PID != q.PID || x.URL == "" || x.Pages > 0 && q.Page > x.Pages {
			return b, provider.ErrPage
		}
		b.Works = []model.Work{x}
	} else {
		if data.Illusts == nil {
			return b, provider.ErrAPI
		}
		for _, w := range data.Illusts {
			b.Works = append(b.Works, w.normalize(q))
		}
		b.Next = continuation(data.Next, path)
	}
	return b, nil
}
