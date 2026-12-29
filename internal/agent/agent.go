// Package agent 为 Agent 提供取图与只读查询工具，与聊天指令共用内容规则。
package agent

import (
	"log/slog"
	"time"

	"github.com/AlonaBot/AlonaBot/sdk"
	"github.com/AlonaBot/AlonaBot/sdk/errcode"
	"github.com/AlonaBot/AlonaBot/sdk/permission/caller"
	"github.com/AlonaBot/AlonaBot/sdk/tool"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/gallery"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/model"
)

const imageDescription = "查找 Pixiv/Lolicon 插画并直接发到当前会话。只在用户明确要图时调用。" +
	"mode=auto 按配置图源顺序（默认）；search 搜索；recommended 推荐；ranking 榜单；author 画师作品（可搭配 seed_artwork 优先发同作品其他页）；related 关联作品；artwork 指定作品（可用 targets 一次指定多张）。" +
	"仅 sent 已确认送达，uncertain 状态未知，均勿重发。partial=true 时说明未完整送达的情况，不要再次调用。还需要文字回复时传 continue_reply=true。"

// TargetInput 描述单个指定作品页。
type TargetInput struct {
	Artwork string `json:"artwork" jsonschema:"Pixiv 作品 ID 或链接"`
	Page    int    `json:"page,omitempty" jsonschema:"页码，从 1 开始，默认 1"`
}

// QueryInput 包含取图与只读作品查询共用的模式和筛选参数。
type QueryInput struct {
	Mode                   string        `json:"mode,omitempty" jsonschema:"取图模式：auto、search、recommended、ranking、author、related、artwork（只读查询另支持 recent）"`
	Tags                   string        `json:"tags,omitempty" jsonschema:"空格分隔的关键词，需要同时匹配，最多 48 个字符"`
	SearchTarget           string        `json:"search_target,omitempty" jsonschema:"仅 search：partial_match_for_tags、exact_match_for_tags 或 title_and_caption"`
	Sort                   string        `json:"sort,omitempty" jsonschema:"仅 search：date_desc 或 date_asc"`
	StartDate              string        `json:"start_date,omitempty" jsonschema:"仅 search：开始日期 YYYY-MM-DD"`
	EndDate                string        `json:"end_date,omitempty" jsonschema:"仅 search：结束日期 YYYY-MM-DD"`
	ArtworkID              string        `json:"artwork_id,omitempty" jsonschema:"Pixiv 作品 ID 或链接"`
	Page                   int           `json:"page,omitempty" jsonschema:"作品的页码，从 1 开始"`
	Targets                []TargetInput `json:"targets,omitempty" jsonschema:"仅发图工具 artwork：按顺序指定 1 至 20 个作品页"`
	Ranking                string        `json:"ranking,omitempty" jsonschema:"仅 ranking：day、week、month、week_rookie、week_original、day_male 或 day_female"`
	Date                   string        `json:"date,omitempty" jsonschema:"仅 ranking：指定榜单日期 YYYY-MM-DD"`
	UserID                 string        `json:"user_id,omitempty" jsonschema:"仅 author：Pixiv 画师 ID 或主页链接"`
	SeedArtwork            string        `json:"seed_artwork,omitempty" jsonschema:"仅 author：种子作品 ID 或链接，优先取同作品其他页再回退该画师其他图"`
	SeedPage               int           `json:"seed_page,omitempty" jsonschema:"仅 author 搭配 seed_artwork：跳过已发过的种子页码，默认 1"`
	PreferSameArtworkPages *bool         `json:"prefer_same_artwork_pages,omitempty" jsonschema:"仅 author 搭配 seed_artwork：默认 true 优先发同作品其他页"`
	IllustID               string        `json:"illust_id,omitempty" jsonschema:"仅 related：种子作品 ID 或链接"`
	Orientation            string        `json:"orientation,omitempty" jsonschema:"画幅方向：any、landscape、portrait 或 square"`
	AspectRatio            float64       `json:"aspect_ratio,omitempty" jsonschema:"目标宽/高比例，例如 16:9 传 1.7777778"`
	RatioTolerance         *float64      `json:"ratio_tolerance,omitempty" jsonschema:"宽高比绝对容差，需配合 aspect_ratio 使用"`
	MinWidth               int           `json:"min_width,omitempty" jsonschema:"最小像素宽度，0 不限"`
	MinHeight              int           `json:"min_height,omitempty" jsonschema:"最小像素高度，0 不限"`
}

// Input 是 get_pixiv_image 的参数。
type Input struct {
	QueryInput
	ContinueReply bool    `json:"continue_reply,omitempty" jsonschema:"发图后还需要模型继续回复时设为 true"`
	Count         int     `json:"count,omitempty" jsonschema:"图片张数，默认 1，最多 20"`
	SendMode      string  `json:"send_mode,omitempty" jsonschema:"发送方式：single（默认逐张直发）、forward（合并转发）或 auto（按配置阈值）"`
	MaxSizeMiB    float64 `json:"max_size_mib,omitempty" jsonschema:"本次单图大小上限（MiB），只能收紧不能放宽"`
}

// Artwork 是一张作品的摘要。
type Artwork struct {
	PID      string   `json:"pid"`
	Title    string   `json:"title"`
	Author   string   `json:"author"`
	AuthorID string   `json:"author_id,omitempty"`
	Page     int      `json:"page,omitempty"`
	Pages    int      `json:"pages,omitempty"`
	Tags     []string `json:"tags,omitempty"`
}

// Output 告诉模型发出了哪些图片。
type Output struct {
	Partial   bool      `json:"partial,omitempty"`
	Uncertain []Artwork `json:"uncertain,omitempty"`
	Sent      []Artwork `json:"sent"`
}

// Register 登记全部取图与只读查询工具。
func Register(p *sdk.Plugin, g *gallery.Gallery) {
	p.Tool("get_pixiv_image").Description(imageDescription).Effect(tool.Write).Permission(caller.Any).
		Handle(func(c *sdk.ToolContext, in Input) (Output, error) {
			start := time.Now()
			out := Output{Sent: []Artwork{}}
			q, targets, sendOpts, err := in.parse()
			if err != nil {
				return out, err
			}
			if c.Session() == "" {
				return out, errcode.NoDefaultTarget.New("当前没有可以接收图片的会话")
			}
			sendOpts.Targets = targets
			result, err := g.SendWithOptions(c, q, sendOpts)
			if err != nil {
				if c.Err() != nil {
					slog.Warn("Agent image tool context ended before completion",
						"session", c.Session(), "mode", string(q.Mode), "ctx_err", c.Err(),
						"error", err, "elapsed_ms", time.Since(start).Milliseconds())
					return out, c.Err()
				}
				slog.Warn("Agent image tool failed",
					"session", c.Session(), "mode", string(q.Mode),
					"error", err, "elapsed_ms", time.Since(start).Milliseconds())
				return out, errcode.FailedPrecondition.New(err.Error())
			}
			for _, w := range result.Sent {
				out.Sent = append(out.Sent, summarizeWork(w))
			}
			for _, w := range result.Uncertain {
				out.Uncertain = append(out.Uncertain, summarizeWork(w))
			}
			out.Partial = result.Partial || len(out.Sent) < q.Count
			slog.Info("Agent image tool finished",
				"session", c.Session(), "mode", string(q.Mode), "requested", q.Count,
				"sent", len(out.Sent), "uncertain", len(out.Uncertain),
				"partial", out.Partial, "elapsed_ms", time.Since(start).Milliseconds())
			if !in.ContinueReply && !out.Partial {
				return out, c.Terminate()
			}
			return out, nil
		})
	registerReadTools(p, g)
}

func summarizeWork(w model.Work) Artwork {
	return Artwork{
		PID:      w.PID,
		Title:    w.Title,
		Author:   w.Author,
		AuthorID: w.AuthorID,
		Page:     w.Page,
		Pages:    w.Pages,
		Tags:     w.Tags,
	}
}
