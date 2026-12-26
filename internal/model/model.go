// Package model 定义查询条件、筛选参数和作品，是各图源与取图流程之间的共同语言。
package model

import "math"

// Mode 是取图方式。新增方式时在这里加一个常量，再让支持它的图源在 Traits.Modes 中声明。
type Mode string

const (
	Search      Mode = "search"      // 按 Query.Tag 搜索，没有关键词时随机推荐。
	Recommended Mode = "recommended" // 获取账号推荐作品。
	Artwork     Mode = "artwork"     // 取 Query.PID 指定的作品页。
	Ranking     Mode = "ranking"     // 按 Query.Rank 指定的榜单顺序取图。
	Author      Mode = "author"      // 按画师 ID 或种子作品取图。
	Related     Mode = "related"     // 按种子作品获取关联推荐。
)

// Selection 描述可选的画幅与像素下限筛选。零值表示不限制。
type Selection struct {
	Orientation       string  // any、空串、landscape、portrait 或 square。
	AspectRatio       float64 // 目标宽/高比例，<= 0 表示不限制。
	RatioTolerance    float64 // 宽高比绝对容差。
	HasRatioTolerance bool    // 为 false 时使用 min(0.1, AspectRatio/2)。
	MinWidth          int     // 最小像素宽度，0 表示不限制。
	MinHeight         int     // 最小像素高度，0 表示不限制。
}

// Active 报告是否启用了任意一项画幅或像素筛选。
func (s Selection) Active() bool {
	orientation := s.Orientation
	return (orientation != "" && orientation != "any") ||
		s.AspectRatio > 0 ||
		s.MinWidth > 0 ||
		s.MinHeight > 0
}

// Matches 报告给定的宽高是否满足筛选条件。未知尺寸（<= 0）返回 false。
func (s Selection) Matches(width, height int) bool {
	if !s.Active() {
		return true
	}
	if width <= 0 || height <= 0 {
		return false
	}
	if s.MinWidth > 0 && width < s.MinWidth {
		return false
	}
	if s.MinHeight > 0 && height < s.MinHeight {
		return false
	}
	switch s.Orientation {
	case "", "any":
	case "landscape":
		if width <= height {
			return false
		}
	case "portrait":
		if width >= height {
			return false
		}
	case "square":
		if width != height {
			return false
		}
	default:
		return false
	}
	if s.AspectRatio > 0 {
		tol := s.RatioTolerance
		if !s.HasRatioTolerance {
			tol = min(0.1, s.AspectRatio/2)
		}
		if tol < 0 || tol >= s.AspectRatio {
			return false
		}
		ratio := float64(width) / float64(height)
		if math.Abs(ratio-s.AspectRatio) > tol {
			return false
		}
	}
	return true
}

// Stats 记录作品的公开互动统计。字段为 nil 表示上游未提供或补查失败。
type Stats struct {
	Likes     *int `json:"total_likes"`
	Bookmarks *int `json:"total_bookmarks"`
	Views     *int `json:"total_view"`
}

// User 描述公开的画师身份信息。
type User struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Account string `json:"account"`
}

// ArtworkTarget 描述一次多目标指定作品请求中的单个作品页。
type ArtworkTarget struct {
	PID  string `json:"pid"`
	Page int    `json:"page"`
}

// Query 是一次取图的条件。
type Query struct {
	Mode                   Mode
	Tag                    string // 空格分隔的关键词，需要同时匹配。
	SearchTarget           string // partial_match_for_tags、exact_match_for_tags 或 title_and_caption。
	Sort                   string // date_desc 或 date_asc。
	StartDate              string // 可选 YYYY-MM-DD。
	EndDate                string // 可选 YYYY-MM-DD。
	PID                    string
	Rank                   string // day、week、month、week_rookie、week_original、day_male 或 day_female。
	Date                   string // 可选榜单日期 YYYY-MM-DD。
	AuthorID               string // 作者模式的目标画师 ID。
	SeedPID                string // 作者模式的种子作品 ID。
	SeedPage               int    // 作者模式跳过已发过的种子页码，从 1 开始。
	PreferSameArtworkPages bool   // 作者模式带种子作品时是否优先返回同作品其他页。
	Quality                string // original、large 或 medium。
	Page                   int    // 作品页码，从 1 开始。
	Count                  int
	Selection              Selection
	// Adult 允许混合成人分级，ExcludeAI 排除 AI 作品，Portrait 只要适合卡片的竖图。
	Adult, ExcludeAI, Portrait bool
}

// HasSearchOptions 报告是否指定了非默认的关键词搜索扩展参数。
func (q Query) HasSearchOptions() bool {
	return (q.SearchTarget != "" && q.SearchTarget != "partial_match_for_tags") ||
		(q.Sort != "" && q.Sort != "date_desc") ||
		q.StartDate != "" ||
		q.EndDate != ""
}

// Work 是一张可以下载的作品页。
type Work struct {
	PID, Title, Author string
	AuthorID           string
	URL                string // 所选画质的图片地址，图源没有提供时为空。
	FallbackURL        string // 原图超限时用于自动降档的备用画质地址（通常为 large）。
	Page, Pages        int    // 页码从 1 开始。Pages 为 0 表示图源没有提供总页数。
	Width, Height      int
	Tags               []string // 包含图源提供的译名。
	Rating             int      // 0 为全年龄，1 为 R18，2 为 R18G，-1 表示图源没有提供。
	AI, Manga, Ugoira  bool
	Stats              *Stats
}

// Batch 是图源一次返回的候选作品。
type Batch struct {
	Works []Work
	Next  string // 下一批的游标，只有分页的图源会提供，为空表示没有更多。
}

// 竖图的宽高比范围，接近 3:4。
const PortraitMin, PortraitMax = 0.6, 0.9

// Portrait 报告作品是否为适合卡片的竖图，没有尺寸信息时为 false。
func (w Work) Portrait() bool {
	ratio := float64(w.Width) / float64(max(w.Height, 1))
	return ratio >= PortraitMin && ratio <= PortraitMax
}
