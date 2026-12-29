package pixiv

import (
	"strconv"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/model"
)

// aiGenerated 是 AI 作品的 illust_ai_type 值。
const aiGenerated = 2

// links 是同一页的各档图片地址。
type links struct{ Original, Large, Medium string }

// work 是接口返回的作品，单页和多页作品的原图放在不同字段。
type work struct {
	ID    int64
	Title string
	Type  string
	User  struct {
		ID      int64
		Name    string
		Account string
	}
	AI            int `json:"illust_ai_type"`
	Width, Height int
	Rating        *int  `json:"x_restrict"`
	Visible       *bool `json:"visible"`
	Restrict      int   `json:"restrict"`
	TotalView     *int  `json:"total_view"`
	TotalBookmark *int  `json:"total_bookmarks"`
	Tags          []struct {
		Name        string
		Translation string `json:"translated_name"`
	}
	Count  int   `json:"page_count"`
	Images links `json:"image_urls"`
	Single struct {
		URL string `json:"original_image_url"`
	} `json:"meta_single_page"`
	Pages []struct {
		Images links `json:"image_urls"`
	} `json:"meta_pages"`
}

func intPtr(v *int) *int {
	if v == nil || *v < 0 {
		return nil
	}
	n := *v
	return &n
}

// normalize 转成通用作品，取 q 指定的页和画质。没有对应图片或不可见时 URL 为空，由调用方跳过或报错。
func (w work) normalize(q model.Query) model.Work {
	page := q.Page
	if page < 1 {
		page = 1
	}
	x := model.Work{
		PID:    strconv.FormatInt(w.ID, 10),
		Title:  w.Title,
		Page:   page,
		Pages:  w.Count,
		Rating: -1,
		Author: w.User.Name,
		Width:  w.Width,
		Height: w.Height,
		AI:     w.AI == aiGenerated,
		Manga:  w.Type == "manga",
		Ugoira: w.Type == "ugoira",
	}
	// 作品级宽高仅描述首页。其余页按实际图片尺寸筛选。
	if page > 1 {
		x.Width, x.Height = 0, 0
	}
	if w.User.ID > 0 {
		x.AuthorID = strconv.FormatInt(w.User.ID, 10)
	}
	if w.Rating != nil {
		x.Rating = *w.Rating
	}
	if v, b := intPtr(w.TotalView), intPtr(w.TotalBookmark); v != nil || b != nil {
		x.Stats = &model.Stats{Views: v, Bookmarks: b}
	}
	for _, tag := range w.Tags {
		x.Tags = append(x.Tags, tag.Name, tag.Translation)
	}
	if (w.Visible != nil && !*w.Visible) || w.Restrict != 0 {
		return x
	}
	imgs := w.Images
	imgs.Original = w.Single.URL
	if len(w.Pages) > 0 || w.Count > 1 || page > 1 {
		if page > len(w.Pages) {
			return x
		}
		imgs = w.Pages[page-1].Images
	}
	setQuality(&x, imgs, q.Quality)
	return x
}

func setQuality(x *model.Work, imgs links, quality string) {
	x.URL, x.FallbackURL = "", ""
	switch quality {
	case "original":
		x.URL = imgs.Original
		if imgs.Large != "" && imgs.Large != imgs.Original {
			x.FallbackURL = imgs.Large
		}
	case "large":
		x.URL = imgs.Large
	case "medium":
		x.URL = imgs.Medium
	}
}
