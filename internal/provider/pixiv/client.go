// Package pixiv 使用 Pixiv 移动端接口与公开 Web 接口访问作品、榜单、画师和关联推荐。
// 未配置刷新令牌时自动降级为公开 Web 接口，仅支持全年龄指定作品与榜单。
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

// base 是移动端 v1 接口地址，baseV2 是 v2 接口地址，agent 是对应的客户端标识。
const (
	base   = "https://app-api.pixiv.net/v1/"
	baseV2 = "https://app-api.pixiv.net/v2/"
	agent  = "PixivIOSApp/7.13.3 (iOS 14.6; iPhone13,2)"
)

// Client 访问 Pixiv，可以并发使用。访问令牌在首次请求时取得，过期后自动更新。
type Client struct {
	HTTP    *http.Client
	Refresh string // 刷新令牌，为空时降级为公开 Web 接口（仅全年龄指定作品和榜单）。

	mu     sync.Mutex // 保护下面的字段，并避免同时更新令牌。
	access string
	expiry time.Time
}

// Traits 声明 Pixiv 的能力。有刷新令牌时开放全部模式，无令牌时仅开放可匿名访问的指定作品和榜单。
func (c *Client) Traits() provider.Traits {
	t := provider.Traits{
		ID:            "pixiv",
		Paged:         true,
		SearchOptions: true,
		ImageHosts:    []string{"i.pximg.net"},
		Referer:       "https://www.pixiv.net/",
	}
	if c.Refresh != "" {
		t.Modes = []model.Mode{model.Search, model.Recommended, model.Artwork, model.Ranking, model.Author, model.Related}
	} else {
		t.Modes = []model.Mode{model.Artwork, model.Ranking}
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

// relatedArrayKey 匹配关联作品接口用来传递种子和已看作品的数组参数。
var relatedArrayKey = regexp.MustCompile(`^(viewed|seed_illust_ids)(\[[0-9]*\])?$`)

// continuation 从上游给出的下一页地址中取出翻页参数，地址不可信时返回空。
// 不直接访问该地址，也不让它改变原来的搜索条件。
func continuation(raw, path string) string {
	return continuationFor(raw, "/v1/"+path, path)
}

func continuationFor(raw, expectedPath, path string) string {
	u, e := url.Parse(raw)
	if e != nil || u.Scheme != "https" || u.Host != "app-api.pixiv.net" || u.User != nil || u.Path != expectedPath || u.Fragment != "" {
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
		} else if path == "illust/related" && relatedArrayKey.MatchString(k) {
			for _, v := range vs {
				if _, err := strconv.ParseUint(v, 10, 64); err != nil {
					return ""
				}
				out.Add(k, v)
			}
		}
	}
	return out.Encode()
}

// Fetch 按 q.Mode 请求作品。无刷新令牌时仅对指定作品与榜单降级为公开 Web 接口。
func (c *Client) Fetch(ctx context.Context, q model.Query, cursor string) (model.Batch, error) {
	if c.Refresh == "" {
		switch q.Mode {
		case model.Artwork:
			return c.fetchWebArtwork(ctx, q)
		case model.Ranking:
			return c.fetchWebRanking(ctx, q, cursor)
		default:
			return model.Batch{}, provider.ErrAuthRequired
		}
	}

	var b model.Batch
	params := url.Values{"filter": {"for_ios"}}
	apiBase := base
	expectedPrefix := "/v1/"
	path := "illust/recommended"
	switch {
	case q.Mode == model.Artwork:
		path = "illust/detail"
		params.Set("illust_id", q.PID)
	case q.Mode == model.Ranking:
		path = "illust/ranking"
		params.Set("mode", q.Rank)
		if q.Date != "" {
			params.Set("date", q.Date)
		}
	case q.Mode == model.Author:
		path = "user/illusts"
		params.Set("user_id", q.AuthorID)
		params.Set("type", "illust")
	case q.Mode == model.Related:
		apiBase = baseV2
		expectedPrefix = "/v2/"
		path = "illust/related"
		params.Set("illust_id", q.PID)
	case q.Mode == model.Recommended || q.Tag == "":
		params.Set("content_type", "illust")
	default:
		path = "search/illust"
		params.Set("word", q.Tag)
		target := q.SearchTarget
		if target == "" {
			target = "partial_match_for_tags"
		}
		sort := q.Sort
		if sort == "" {
			sort = "date_desc"
		}
		params.Set("search_target", target)
		params.Set("sort", sort)
		if q.StartDate != "" {
			params.Set("start_date", q.StartDate)
		}
		if q.EndDate != "" {
			params.Set("end_date", q.EndDate)
		}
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
	if err := c.get(ctx, apiBase+path+"?"+params.Encode(), &data); err != nil {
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
		b.Next = continuationFor(data.Next, expectedPrefix+path, path)
	}
	return b, nil
}

// SearchUsers 按关键词查询公开画师列表。需要配置刷新令牌。
func (c *Client) SearchUsers(ctx context.Context, word, cursor string) ([]model.User, string, error) {
	if c.Refresh == "" {
		return nil, "", provider.ErrAuthRequired
	}
	params := url.Values{"word": {word}, "filter": {"for_ios"}}
	if cursor != "" {
		values, err := url.ParseQuery(cursor)
		if err != nil {
			return nil, "", provider.ErrAPI
		}
		for k, vals := range values {
			params[k] = vals
		}
	}
	var data struct {
		UserPreviews []struct {
			User struct {
				ID      int64
				Name    string
				Account string
			}
		} `json:"user_previews"`
		Next string `json:"next_url"`
	}
	if err := c.get(ctx, base+"search/user?"+params.Encode(), &data); err != nil {
		return nil, "", err
	}
	if data.UserPreviews == nil {
		return nil, "", provider.ErrAPI
	}
	users := make([]model.User, 0, len(data.UserPreviews))
	for _, preview := range data.UserPreviews {
		if preview.User.ID <= 0 {
			continue
		}
		users = append(users, model.User{
			ID:      strconv.FormatInt(preview.User.ID, 10),
			Name:    preview.User.Name,
			Account: preview.User.Account,
		})
	}
	return users, continuation(data.Next, "search/user"), nil
}

// GetUser 按画师 ID 查询公开画师信息。需要配置刷新令牌。
func (c *Client) GetUser(ctx context.Context, userID string) (model.User, error) {
	if c.Refresh == "" {
		return model.User{}, provider.ErrAuthRequired
	}
	params := url.Values{"user_id": {userID}, "filter": {"for_ios"}}
	var data struct {
		User struct {
			ID      int64
			Name    string
			Account string
		}
	}
	if err := c.get(ctx, base+"user/detail?"+params.Encode(), &data); err != nil {
		return model.User{}, err
	}
	if data.User.ID <= 0 || strconv.FormatInt(data.User.ID, 10) != userID {
		return model.User{}, provider.ErrAPI
	}
	return model.User{
		ID:      strconv.FormatInt(data.User.ID, 10),
		Name:    data.User.Name,
		Account: data.User.Account,
	}, nil
}

// FetchStats 通过公开 Web 接口补查作品互动统计，无需刷新令牌。
func (c *Client) FetchStats(ctx context.Context, pid string) (model.Stats, error) {
	return c.fetchWebStats(ctx, pid)
}
