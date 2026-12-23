// Package model 定义查询条件和作品，是各图源与取图流程之间的共同语言。
package model

// Mode 是取图方式。新增方式时在这里加一个常量，再让支持它的图源在 Traits.Modes 中声明。
type Mode string

const (
	Search  Mode = "search"  // 按 Query.Tag 搜索，没有关键词时随机推荐。
	Artwork Mode = "artwork" // 取 Query.PID 指定的作品页。
	Ranking Mode = "ranking" // 按 Query.Rank 指定的榜单顺序取图。
)

// Query 是一次取图的条件。
type Query struct {
	Mode    Mode
	Tag     string // 空格分隔的关键词，需要同时匹配。
	PID     string
	Rank    string // day、week 或 month。
	Quality string // original、large 或 medium，不会自动降级。
	Page    int    // 作品页码，从 1 开始。
	Count   int
	// Adult 允许混合成人分级，ExcludeAI 排除 AI 作品，Portrait 只要适合卡片的竖图。
	Adult, ExcludeAI, Portrait bool
}

// Work 是一张可以下载的作品页。
type Work struct {
	PID, Title, Author string
	URL                string // 所选画质的图片地址，图源没有提供时为空。
	Page, Pages        int    // 页码从 1 开始。Pages 为 0 表示图源没有提供总页数。
	Width, Height      int
	Tags               []string // 包含图源提供的译名。
	Rating             int      // 0 为全年龄，1 为 R18，2 为 R18G，-1 表示图源没有提供。
	AI, Manga          bool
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
