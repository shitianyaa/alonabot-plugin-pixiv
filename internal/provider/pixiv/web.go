package pixiv

import (
	"context"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/model"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/network"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/provider"
)

const (
	webBase  = "https://www.pixiv.net/"
	webAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
)

var webRankingModes = map[string]string{
	"day":           "daily",
	"week":          "weekly",
	"month":         "monthly",
	"week_rookie":   "rookie",
	"week_original": "original",
	"day_male":      "male",
	"day_female":    "female",
}

// rankingThumbRe 从 ranking.php 返回的缩略图地址提取 img-master 相对路径。
var rankingThumbRe = regexp.MustCompile(`^https://i\.pximg\.net/c/[^/]+/img-master/(img/(?:[0-9]+/)+[1-9][0-9]*_p0_master1200\.jpg)$`)

// getWeb 发送不带认证信息的公开 Web 请求。
func (c *Client) getWeb(ctx context.Context, endpoint string, dst any) error {
	req, err := http.NewRequestWithContext(ctx, "GET", endpoint, nil)
	if err != nil {
		return provider.ErrAPI
	}
	req.Header.Set("User-Agent", webAgent)
	req.Header.Set("Referer", webBase)
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		slog.Warn("Pixiv public web request failed", "path", req.URL.Path, "reason", network.SafeError(err))
		return provider.ErrAPI
	}
	if resp.StatusCode == http.StatusNotFound {
		resp.Body.Close()
		slog.Info("Pixiv public web resource not found", "path", req.URL.Path)
		return provider.ErrPage
	}

	if network.JSON(resp, dst) != nil {
		return provider.ErrAPI
	}
	return nil
}

type webIllustResponse struct {
	Error bool `json:"error"`
	Body  struct {
		IllustID   string `json:"illustId"`
		Title      string `json:"title"`
		IllustType int    `json:"illustType"` // 0 插画，1 漫画，2 动图。
		UserID     string `json:"userId"`
		UserName   string `json:"userName"`
		XRestrict  *int   `json:"xRestrict"`
		IsMasked   bool   `json:"is_masked"`
		AIType     int    `json:"aiType"`
		PageCount  int    `json:"pageCount"`
		Width      int    `json:"width"`
		Height     int    `json:"height"`
		LikeCount  *int   `json:"likeCount"`
		Bookmark   *int   `json:"bookmarkCount"`
		ViewCount  *int   `json:"viewCount"`
		Tags       struct {
			Tags []struct {
				Tag         string            `json:"tag"`
				Translation map[string]string `json:"translation"`
			} `json:"tags"`
		} `json:"tags"`
		URLs struct {
			Original string `json:"original"`
			Regular  string `json:"regular"`
			Small    string `json:"small"`
		} `json:"urls"`
	} `json:"body"`
}

func (c *Client) webDetail(ctx context.Context, pid string) (webIllustResponse, error) {
	var data webIllustResponse
	if err := c.getWeb(ctx, webBase+"ajax/illust/"+url.PathEscape(pid), &data); err != nil {
		return data, err
	}
	body := data.Body
	switch {
	case data.Error:
		return data, provider.ErrPage
	case body.IllustID != pid || body.XRestrict == nil:
		return data, provider.ErrAPI
	case *body.XRestrict == 1:
		return data, provider.ErrAuthRequired
	case *body.XRestrict != 0 || body.IsMasked:
		return data, provider.ErrPage
	}
	return data, nil
}

func (c *Client) fetchWebArtwork(ctx context.Context, q model.Query) (model.Batch, error) {
	var b model.Batch
	data, err := c.webDetail(ctx, q.PID)
	if err != nil {
		return b, err
	}
	body := data.Body
	page := q.Page
	if page < 1 {
		page = 1
	}
	if body.PageCount > 0 && page > body.PageCount {
		return b, provider.ErrPage
	}
	orig, large, medium := body.URLs.Original, body.URLs.Regular, body.URLs.Small
	width, height := body.Width, body.Height
	if body.PageCount > 1 || page > 1 {
		var pagesData struct {
			Error bool `json:"error"`
			Body  []struct {
				URLs struct {
					Original string `json:"original"`
					Regular  string `json:"regular"`
					Small    string `json:"small"`
				} `json:"urls"`
				Width  int `json:"width"`
				Height int `json:"height"`
			} `json:"body"`
		}
		if err := c.getWeb(ctx, webBase+"ajax/illust/"+url.PathEscape(q.PID)+"/pages", &pagesData); err != nil {
			return b, err
		}
		if pagesData.Error || page > len(pagesData.Body) {
			return b, provider.ErrPage
		}
		p := pagesData.Body[page-1]
		orig, large, medium = p.URLs.Original, p.URLs.Regular, p.URLs.Small
		width, height = p.Width, p.Height
	}
	w := model.Work{
		PID:      body.IllustID,
		Title:    body.Title,
		Author:   body.UserName,
		AuthorID: body.UserID,
		Page:     page,
		Pages:    body.PageCount,
		Width:    width,
		Height:   height,
		Rating:   0,
		AI:       body.AIType == aiGenerated,
		Manga:    body.IllustType == 1,
		Ugoira:   body.IllustType == 2,
	}
	for _, t := range body.Tags.Tags {
		w.Tags = append(w.Tags, t.Tag)
		for _, translated := range t.Translation {
			if translated != "" {
				w.Tags = append(w.Tags, translated)
			}
		}
	}
	if l, bm, v := intPtr(body.LikeCount), intPtr(body.Bookmark), intPtr(body.ViewCount); l != nil || bm != nil || v != nil {
		w.Stats = &model.Stats{Likes: l, Bookmarks: bm, Views: v}
	}
	setQuality(&w, links{Original: orig, Large: large, Medium: medium}, q.Quality)
	if w.URL == "" {
		return b, provider.ErrPage
	}
	b.Works = []model.Work{w}
	return b, nil
}

func (c *Client) fetchWebRanking(ctx context.Context, q model.Query, cursor string) (model.Batch, error) {
	var b model.Batch
	mode, ok := webRankingModes[q.Rank]
	if !ok {
		return b, provider.ErrAPI
	}
	page := 1
	if cursor != "" {
		values, err := url.ParseQuery(cursor)
		if err != nil {
			return b, provider.ErrAPI
		}
		n, err := strconv.ParseUint(values.Get("p"), 10, 31)
		if err != nil || n == 0 || len(values) != 1 || len(values["p"]) != 1 {
			return b, provider.ErrAPI
		}
		page = int(n)
	}
	params := url.Values{
		"format":  {"json"},
		"mode":    {mode},
		"content": {"illust"},
		"p":       {strconv.Itoa(page)},
	}
	if q.Date != "" {
		params.Set("date", strings.ReplaceAll(q.Date, "-", ""))
	}
	var data struct {
		Contents []struct {
			IllustID      int64    `json:"illust_id"`
			Title         string   `json:"title"`
			UserID        int64    `json:"user_id"`
			UserName      string   `json:"user_name"`
			URL           string   `json:"url"`
			Tags          []string `json:"tags"`
			Width         int      `json:"width"`
			Height        int      `json:"height"`
			ViewCount     *int     `json:"view_count"`
			IllustType    string   `json:"illust_type"`
			IllustPageCnt string   `json:"illust_page_count"`
			IsMasked      *bool    `json:"is_masked"`
			Rating        *int     `json:"x_restrict"`
			AI            int      `json:"illust_ai_type"`
			IllustContent struct {
				Sexual *int `json:"sexual"`
			} `json:"illust_content_type"`
		} `json:"contents"`
		Next any `json:"next"`
	}
	if err := c.getWeb(ctx, webBase+"ranking.php?"+params.Encode(), &data); err != nil {
		return b, err
	}
	if data.Contents == nil {
		return b, provider.ErrAPI
	}
	for _, item := range data.Contents {
		if item.IllustID <= 0 || item.IsMasked == nil || *item.IsMasked ||
			item.Rating != nil && *item.Rating != 0 || item.IllustContent.Sexual != nil && *item.IllustContent.Sexual != 0 ||
			item.Rating == nil && item.IllustContent.Sexual == nil {
			continue
		}
		masterURL := rankingMasterURL(item.URL, q.Quality)
		if masterURL == "" {
			continue
		}
		pages, _ := strconv.Atoi(item.IllustPageCnt)
		w := model.Work{
			PID:      strconv.FormatInt(item.IllustID, 10),
			Title:    item.Title,
			Author:   item.UserName,
			AuthorID: strconv.FormatInt(item.UserID, 10),
			URL:      masterURL,
			Page:     1,
			Pages:    pages,
			Width:    item.Width,
			Height:   item.Height,
			Tags:     item.Tags,
			Rating:   0,
			AI:       item.AI == aiGenerated,
			Manga:    item.IllustType == "1",
			Ugoira:   item.IllustType == "2",
		}
		if v := intPtr(item.ViewCount); v != nil {
			w.Stats = &model.Stats{Views: v}
		}
		b.Works = append(b.Works, w)
	}
	if nextPage, ok := parseRankingNext(data.Next); ok && nextPage > page {
		b.Next = "p=" + strconv.Itoa(nextPage)
	}
	return b, nil
}

// rankingMasterURL 从榜单缩略图提取可用图片地址，避免盲猜原图扩展名。
func rankingMasterURL(thumb, quality string) string {
	m := rankingThumbRe.FindStringSubmatch(thumb)
	if m == nil {
		return ""
	}
	if quality == "medium" {
		return "https://i.pximg.net/c/540x540_70/img-master/" + m[1]
	}
	return "https://i.pximg.net/img-master/" + m[1]
}

func parseRankingNext(v any) (int, bool) {
	switch x := v.(type) {
	case float64:
		if x >= 1 && x == float64(int(x)) && x <= 1<<31-1 {
			return int(x), true
		}
	case string:
		if n, err := strconv.Atoi(x); err == nil && n >= 1 && n <= 1<<31-1 {
			return n, true
		}
	}
	return 0, false
}

func (c *Client) fetchWebStats(ctx context.Context, pid string) (model.Stats, error) {
	data, err := c.webDetail(ctx, pid)
	if err != nil {
		return model.Stats{}, err
	}
	return model.Stats{
		Likes:     intPtr(data.Body.LikeCount),
		Bookmarks: intPtr(data.Body.Bookmark),
		Views:     intPtr(data.Body.ViewCount),
	}, nil
}
