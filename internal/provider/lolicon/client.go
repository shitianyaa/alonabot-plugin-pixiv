// Package lolicon 通过 Lolicon API 随机取图，不需要认证。接口见 https://docs.api.lolicon.app 。
package lolicon

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/model"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/network"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/provider"
)

// aiGenerated 是 AI 作品的 aiType 值，0 为未知，1 为非 AI。
const aiGenerated = 2

// maxTerms 是接口一次支持的并列关键词数量。
const maxTerms = 3

// Client 访问 Lolicon API，可以并发使用。
type Client struct{ HTTP *http.Client }

// Traits 声明 Lolicon 只支持搜索和随机取图，图片可以经过反代下载。
func (Client) Traits() provider.Traits {
	return provider.Traits{
		ID: "lolicon", Modes: []model.Mode{model.Search}, MaxTerms: maxTerms,
		ImageHosts: []string{"i.pximg.net", "i.pixiv.re", "i.pixiv.cat", "proxy.pixivel.moe"},
		Mirrored:   true, Referer: "https://www.pixiv.net/",
	}
}

// Fetch 每次随机返回最多 20 张作品。接口没有游标，再次调用会得到另一批。
func (c Client) Fetch(ctx context.Context, q model.Query, _ string) (model.Batch, error) {
	var batch model.Batch
	terms := strings.Fields(q.Tag)
	if len(terms) > maxTerms {
		return batch, provider.ErrAPI
	}
	size := map[string]string{"original": "original", "large": "regular", "medium": "small"}[q.Quality]
	params := url.Values{"num": {"20"}, "tag": terms, "size": {size}, "r18": {"0"}, "excludeAI": {strconv.FormatBool(q.ExcludeAI)}}
	if q.Quality == "original" {
		params.Add("size", "regular")
	}
	if q.Adult {
		params.Set("r18", "2")
	}
	if q.Portrait {
		params.Set("aspectRatio", fmt.Sprintf("gt%glt%g", model.PortraitMin, model.PortraitMax))
	}
	req, err := http.NewRequestWithContext(ctx, "GET", "https://api.lolicon.app/setu/v2?"+params.Encode(), nil)
	if err != nil {
		return batch, provider.ErrAPI
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		slog.Warn("Lolicon API request failed", "reason", network.SafeError(err))
		return batch, provider.ErrAPI
	}
	var result struct {
		Error string
		Data  []struct {
			PID           int64
			P             int
			Title, Author string
			Width, Height int
			Tags          []string
			R18           *bool
			AIType        int
			URLs          map[string]string
		}
	}
	if network.JSON(resp, &result) != nil {
		return batch, provider.ErrAPI
	}
	if result.Error != "" || result.Data == nil {
		slog.Warn("Lolicon API returned empty or error payload", "has_error", result.Error != "", "has_data", result.Data != nil)
		return batch, provider.ErrAPI
	}
	for _, x := range result.Data {
		rating := -1
		if x.R18 != nil {
			rating = 0
			if *x.R18 {
				rating = 1
			}
		}
		imgURL := x.URLs[size]
		fallback := ""
		if q.Quality == "original" {
			if imgURL == "" {
				imgURL = x.URLs["regular"]
			} else if x.URLs["regular"] != "" && x.URLs["regular"] != imgURL {
				fallback = x.URLs["regular"]
			}
		}
		batch.Works = append(batch.Works, model.Work{
			PID: strconv.FormatInt(x.PID, 10), Title: x.Title, Author: x.Author, URL: imgURL, FallbackURL: fallback, Tags: x.Tags,
			Page: x.P + 1, Width: x.Width, Height: x.Height, Rating: rating, AI: x.AIType == aiGenerated,
		})
	}
	slog.Debug("Fetched Lolicon candidates", "count", len(batch.Works), "terms", len(terms), "quality", q.Quality)
	return batch, nil
}
