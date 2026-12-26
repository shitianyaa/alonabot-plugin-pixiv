package pixiv

import (
	"context"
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
var rankingThumbRe = regexp.MustCompile(`^https://i\.pximg\.net/c/[^/]+/img-master/(img/.+_master1200\.jpg)$`)

// getWeb 发送不带认证信息的公开 Web 请求。
func (c *Client) getWeb(ctx context.Context, endpoint string, dst any) (int, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", endpoint, nil)
	if err != nil {
		return 0, provider.ErrAPI
	}
	req.Header.Set("User-Agent", webAgent)
	req.Header.Set("Referer", webBase)
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return 0, provider.ErrAPI
	}
	if resp.StatusCode == http.StatusNotFound {
		resp.Body.Close()
		return resp.StatusCode, provider.ErrPage
	}
	status := resp.StatusCode
	if network.JSON(resp, dst) != nil {
		return status, provider.ErrAPI
	}
	return status, nil
}

type webIllustResponse struct {
	Error bool `json:"error"`
	Body  struct {
		IllustID   string `json:"illustId"`
		Title      string `json:"title"`
		IllustType int    `json:"illustType"` // 0 插画，1 漫画，2 动图。
		UserID     string `json:"userId"`
		UserName   string `json:"userName"`
		XRestrict  int    `json:"xRestrict"`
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

func (c *Client) fetchWebArtwork(ctx context.Context, q model.Query) (model.Batch, error) {
	var b model.Batch
	var data webIllustResponse
	if _, err := c.getWeb(ctx, webBase+"ajax/illust/"+url.PathEscape(q.PID), &data); err != nil {
		return b, err
	}
	if data.Error || data.Body.IllustID != q.PID {
		return b, provider.ErrPage
	}
	body := data.Body
	if body.XRestrict != 0 {
		return b, provider.ErrAuthRequired
	}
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
		if _, err := c.getWeb(ctx, webBase+"ajax/illust/"+url.PathEscape(q.PID)+"/pages", &pagesData); err != nil {
			return b, err
		}
		if pagesData.Error || page > len(pagesData.Body) {
			return b, provider.ErrPage
		}
		p := pagesData.Body[page-1]
		orig, large, medium = p.URLs.Original, p.URLs.Regular, p.URLs.Small
		if p.Width > 0 && p.Height > 0 {
			width, height = p.Width, p.Height
		}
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
	switch q.Quality {
	case "original":
		w.URL = orig
		if large != "" && large != orig {
			w.FallbackURL = large
		}
	case "large":
		w.URL = large
	case "medium":
		w.URL = medium
	}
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
		if raw := values.Get("p"); raw != "" {
			n, err := strconv.Atoi(raw)
			if err != nil || n < 1 {
				return b, provider.ErrAPI
			}
			page = n
		}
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
			IsMasked      bool     `json:"is_masked"`
			IllustContent struct {
				Sexual int `json:"sexual"`
			} `json:"illust_content_type"`
		} `json:"contents"`
		Next any `json:"next"`
	}
	if _, err := c.getWeb(ctx, webBase+"ranking.php?"+params.Encode(), &data); err != nil {
		return b, err
	}
	if data.Contents == nil {
		return b, provider.ErrAPI
	}
	for _, item := range data.Contents {
		if item.IsMasked {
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
		if x >= 1 {
			return int(x), true
		}
	case string:
		if n, err := strconv.Atoi(x); err == nil && n >= 1 {
			return n, true
		}
	}
	return 0, false
}

func (c *Client) fetchWebStats(ctx context.Context, pid string) (model.Stats, error) {
	var data webIllustResponse
	if _, err := c.getWeb(ctx, webBase+"ajax/illust/"+url.PathEscape(pid), &data); err != nil {
		return model.Stats{}, err
	}
	if data.Error || data.Body.IllustID != pid {
		return model.Stats{}, provider.ErrAPI
	}
	return model.Stats{
		Likes:     intPtr(data.Body.LikeCount),
		Bookmarks: intPtr(data.Body.Bookmark),
		Views:     intPtr(data.Body.ViewCount),
	}, nil
}
