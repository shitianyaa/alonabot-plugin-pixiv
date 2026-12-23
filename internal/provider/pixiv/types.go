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
	ID            int64
	Title         string
	Type          string
	User          struct{ Name string }
	AI            int `json:"illust_ai_type"`
	Width, Height int
	Rating        *int `json:"x_restrict"`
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

// normalize 转成通用作品，取 q 指定的页和画质。没有对应图片时 URL 为空，由调用方跳过或报错。
func (w work) normalize(q model.Query) model.Work {
	x := model.Work{PID: strconv.FormatInt(w.ID, 10), Title: w.Title, Page: q.Page, Pages: w.Count, Rating: -1,
		Author: w.User.Name, Width: w.Width, Height: w.Height, AI: w.AI == aiGenerated, Manga: w.Type == "manga"}
	if w.Rating != nil {
		x.Rating = *w.Rating
	}
	for _, tag := range w.Tags {
		x.Tags = append(x.Tags, tag.Name, tag.Translation)
	}
	imgs := w.Images
	imgs.Original = w.Single.URL
	if q.Page < 1 {
		return x
	}
	if len(w.Pages) > 0 || w.Count > 1 || q.Page > 1 {
		if q.Page > len(w.Pages) {
			return x
		}
		imgs = w.Pages[q.Page-1].Images
	}
	switch q.Quality {
	case "original":
		x.URL = imgs.Original
	case "large":
		x.URL = imgs.Large
	case "medium":
		x.URL = imgs.Medium
	}
	return x
}
