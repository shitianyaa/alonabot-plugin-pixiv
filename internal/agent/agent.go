// Package agent 为 Agent 提供取图与只读查询工具，与聊天指令共用内容规则。
package agent

import (
	"cmp"
	"log/slog"
	"math"
	"slices"
	"strings"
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

func (in Input) parse() (model.Query, []model.ArtworkTarget, gallery.SendOptions, error) {
	sendMode := cmp.Or(in.SendMode, "single")
	if !slices.Contains([]string{"single", "forward", "auto"}, sendMode) {
		return model.Query{}, nil, gallery.SendOptions{}, errcode.InvalidArgument.New("send_mode 须为 single、forward 或 auto")
	}
	var maxBytes int64
	if in.MaxSizeMiB != 0 {
		if in.MaxSizeMiB < 0 || in.MaxSizeMiB >= 1<<43 || math.IsNaN(in.MaxSizeMiB) || math.IsInf(in.MaxSizeMiB, 0) {
			return model.Query{}, nil, gallery.SendOptions{}, errcode.InvalidArgument.New("max_size_mib 须为可换算成字节的正数")
		}
		maxBytes = max(int64(in.MaxSizeMiB*(1<<20)), 1)
	}
	q, targets, err := in.QueryInput.parse(false)
	if err != nil {
		return model.Query{}, nil, gallery.SendOptions{}, err
	}
	count := cmp.Or(in.Count, 1)
	if count < 1 || count > 20 {
		return model.Query{}, nil, gallery.SendOptions{}, errcode.InvalidArgument.New("count 须在 1 至 20 之间")
	}
	if len(targets) > 0 {
		if in.Count != 0 && in.Count != len(targets) {
			return model.Query{}, nil, gallery.SendOptions{}, errcode.InvalidArgument.New("传入 targets 时，count 须省略或与去重后的目标数一致")
		}
		count = len(targets)
	} else if q.Mode == model.Artwork {
		if count != 1 {
			return model.Query{}, nil, gallery.SendOptions{}, errcode.InvalidArgument.New("单件作品只支持一页，请用 targets 指定多页")
		}
	}
	q.Count = count
	return q, targets, gallery.SendOptions{SendMode: sendMode, MaxSizeBytes: maxBytes}, nil
}

func (in QueryInput) parse(allowRecent bool) (model.Query, []model.ArtworkTarget, error) {
	if in.Tags != "" && strings.TrimSpace(in.Tags) == "" {
		return model.Query{}, nil, errcode.InvalidArgument.New("关键词不能为空白")
	}
	in.Tags = strings.TrimSpace(in.Tags)
	mode := in.Mode
	if mode == "" {
		chosen := 0
		for _, v := range []string{in.Tags, in.ArtworkID, in.Ranking, in.UserID, in.SeedArtwork, in.IllustID} {
			if v != "" {
				chosen++
			}
		}
		if len(in.Targets) > 0 {
			chosen++
		}
		if chosen > 1 && !(in.UserID != "" && in.SeedArtwork != "" && chosen == 2) {
			return model.Query{}, nil, errcode.InvalidArgument.New("请只指定一种查询方式")
		}
		switch {
		case in.Tags != "" || in.SearchTarget != "" || in.Sort != "" || in.StartDate != "" || in.EndDate != "":
			mode = "search"
		case len(in.Targets) > 0 || in.ArtworkID != "":
			mode = "artwork"
		case in.Ranking != "":
			mode = "ranking"
		case in.UserID != "" || in.SeedArtwork != "":
			mode = "author"
		case in.IllustID != "":
			mode = "related"
		default:
			mode = "auto"
		}
	}

	if allowRecent && in.Targets != nil {
		return model.Query{}, nil, errcode.InvalidArgument.New("只读查询不支持 targets，请使用 artwork_id 查询单件作品")
	}
	if err := in.validateMode(mode); err != nil {
		return model.Query{}, nil, err
	}
	if !model.ValidTag(in.Tags) {
		return model.Query{}, nil, errcode.InvalidArgument.New("关键词最多 48 个字符")
	}
	sel, err := parseSelection(in)
	if err != nil {
		return model.Query{}, nil, err
	}

	q := model.Query{
		Tag:                    in.Tags,
		Page:                   cmp.Or(in.Page, 1),
		Selection:              sel,
		PreferSameArtworkPages: mode == "author" && in.SeedArtwork != "",
	}
	if q.Page < 1 {
		return model.Query{}, nil, errcode.InvalidArgument.New("page 须为正整数")
	}
	if in.PreferSameArtworkPages != nil {
		q.PreferSameArtworkPages = *in.PreferSameArtworkPages
	}

	switch mode {
	case "recent":
		if !allowRecent {
			return model.Query{}, nil, errcode.InvalidArgument.New("mode=recent 仅支持只读作品查询")
		}
		q.Mode = "recent"
	case "auto":
		q.Mode = model.Search
	case "search":
		if q.Tag == "" {
			return model.Query{}, nil, errcode.InvalidArgument.New("mode=search 需要提供 tags")
		}
		q.Mode = model.Search
		if in.SearchTarget != "" {
			if !slices.Contains([]string{"partial_match_for_tags", "exact_match_for_tags", "title_and_caption"}, in.SearchTarget) {
				return model.Query{}, nil, errcode.InvalidArgument.New("search_target 无效")
			}
			q.SearchTarget = in.SearchTarget
		}
		if in.Sort != "" {
			if in.Sort != "date_desc" && in.Sort != "date_asc" {
				return model.Query{}, nil, errcode.InvalidArgument.New("sort 仅支持 date_desc 或 date_asc")
			}
			q.Sort = in.Sort
		}
		if in.StartDate != "" {
			d, ok := model.ParseDate(in.StartDate)
			if !ok {
				return model.Query{}, nil, errcode.InvalidArgument.New("start_date 须为 YYYY-MM-DD")
			}
			q.StartDate = d
		}
		if in.EndDate != "" {
			d, ok := model.ParseDate(in.EndDate)
			if !ok {
				return model.Query{}, nil, errcode.InvalidArgument.New("end_date 须为 YYYY-MM-DD")
			}
			q.EndDate = d
		}
		if q.StartDate != "" && q.EndDate != "" && q.StartDate > q.EndDate {
			return model.Query{}, nil, errcode.InvalidArgument.New("start_date 不能晚于 end_date")
		}
	case "recommended":
		q.Mode = model.Recommended
	case "ranking":
		q.Mode = model.Ranking
		rank, ok := model.ParseRank(cmp.Or(in.Ranking, "day"))
		if !ok {
			return model.Query{}, nil, errcode.InvalidArgument.New("ranking 参数无效")
		}
		q.Rank = rank
		if in.Date != "" {
			d, ok := model.ParseDate(in.Date)
			if !ok {
				return model.Query{}, nil, errcode.InvalidArgument.New("date 须为 YYYY-MM-DD")
			}
			q.Date = d
		}
	case "author":
		q.Mode = model.Author
		if in.UserID == "" && in.SeedArtwork == "" {
			return model.Query{}, nil, errcode.InvalidArgument.New("author 模式需要提供 user_id 或 seed_artwork")
		}
		if in.UserID != "" {
			uid, ok := model.ParseUserID(in.UserID)
			if !ok {
				return model.Query{}, nil, errcode.InvalidArgument.New("user_id 须为正整数或画师主页链接")
			}
			q.AuthorID = uid
		}
		if in.SeedArtwork != "" {
			pid, ok := model.ParseArtworkID(in.SeedArtwork)
			if !ok {
				return model.Query{}, nil, errcode.InvalidArgument.New("seed_artwork 须为作品 ID 或链接")
			}
			q.SeedPID = pid
			q.SeedPage = cmp.Or(in.SeedPage, 1)
			if q.SeedPage < 1 {
				return model.Query{}, nil, errcode.InvalidArgument.New("seed_page 须为正整数")
			}
		}
	case "related":
		q.Mode = model.Related
		pid, ok := model.ParseArtworkID(cmp.Or(in.IllustID, in.ArtworkID))
		if !ok {
			return model.Query{}, nil, errcode.InvalidArgument.New("related 模式需要提供有效的 illust_id")
		}
		q.PID = pid
	case "artwork":
		q.Mode = model.Artwork
		if len(in.Targets) > 0 {
			if len(in.Targets) > 20 {
				return model.Query{}, nil, errcode.InvalidArgument.New("targets 最多支持 20 项")
			}
			seen := make(map[model.ArtworkTarget]bool, len(in.Targets))
			targets := make([]model.ArtworkTarget, 0, len(in.Targets))
			for _, item := range in.Targets {
				pid, ok := model.ParseArtworkID(item.Artwork)
				if !ok {
					return model.Query{}, nil, errcode.InvalidArgument.New("targets.artwork 须为作品 ID 或链接")
				}
				page := cmp.Or(item.Page, 1)
				if page < 1 {
					return model.Query{}, nil, errcode.InvalidArgument.New("targets.page 须为正整数")
				}
				t := model.ArtworkTarget{PID: pid, Page: page}
				if !seen[t] {
					seen[t] = true
					targets = append(targets, t)
				}
			}
			return q, targets, nil
		}
		pid, ok := model.ParseArtworkID(in.ArtworkID)
		if !ok {
			return model.Query{}, nil, errcode.InvalidArgument.New("artwork 模式需要提供有效的 artwork_id 或 targets")
		}
		q.PID = pid
	default:
		return model.Query{}, nil, errcode.InvalidArgument.New("不支持的 mode：" + mode)
	}
	return q, nil, nil
}

func (in QueryInput) validateMode(mode string) error {
	switch {
	case in.Targets != nil && (mode != "artwork" || len(in.Targets) == 0 || in.ArtworkID != "" || in.Page != 0):
		return errcode.InvalidArgument.New("targets 仅用于指定作品，不能为空或与 artwork_id、page 并用")
	case in.Page != 0 && mode != "artwork", in.ArtworkID != "" && mode != "artwork" && mode != "related":
		return errcode.InvalidArgument.New("作品 ID 或页码与模式不匹配")
	case in.IllustID != "" && (mode != "related" || in.ArtworkID != ""):
		return errcode.InvalidArgument.New("illust_id 仅用于关联推荐，不能与 artwork_id 并用")
	case (in.UserID != "" || in.SeedArtwork != "") && mode != "author",
		(in.SeedPage != 0 || in.PreferSameArtworkPages != nil) && in.SeedArtwork == "":
		return errcode.InvalidArgument.New("画师或种子参数与模式不匹配")
	case (in.Ranking != "" || in.Date != "") && mode != "ranking":
		return errcode.InvalidArgument.New("ranking 和 date 仅用于榜单")
	case in.Tags != "" && mode != "auto" && mode != "search",
		(in.SearchTarget != "" || in.Sort != "" || in.StartDate != "" || in.EndDate != "") && mode != "search":
		return errcode.InvalidArgument.New("搜索条件与模式不匹配")
	case mode == "recent" && (in.Orientation != "" || in.AspectRatio != 0 || in.RatioTolerance != nil || in.MinWidth != 0 || in.MinHeight != 0):
		return errcode.InvalidArgument.New("recent 不支持尺寸筛选")
	}
	return nil
}

func parseSelection(in QueryInput) (model.Selection, error) {
	orientation := cmp.Or(in.Orientation, "any")
	if !slices.Contains([]string{"any", "landscape", "portrait", "square"}, orientation) {
		return model.Selection{}, errcode.InvalidArgument.New("orientation 须为 any、landscape、portrait 或 square")
	}
	if in.MinWidth < 0 || in.MinHeight < 0 {
		return model.Selection{}, errcode.InvalidArgument.New("min_width 和 min_height 不能为负数")
	}
	sel := model.Selection{
		Orientation: orientation,
		AspectRatio: in.AspectRatio,
		MinWidth:    in.MinWidth,
		MinHeight:   in.MinHeight,
	}
	if in.AspectRatio < 0 || math.IsNaN(in.AspectRatio) || math.IsInf(in.AspectRatio, 0) {
		return model.Selection{}, errcode.InvalidArgument.New("aspect_ratio 须为正数")
	}
	if in.RatioTolerance != nil {
		if in.AspectRatio <= 0 {
			return model.Selection{}, errcode.InvalidArgument.New("ratio_tolerance 需配合 aspect_ratio 使用")
		}
		tol := *in.RatioTolerance
		if tol < 0 || tol >= in.AspectRatio || math.IsNaN(tol) || math.IsInf(tol, 0) {
			return model.Selection{}, errcode.InvalidArgument.New("ratio_tolerance 须大于等于 0 且小于 aspect_ratio")
		}
		sel.RatioTolerance = tol
		sel.HasRatioTolerance = true
	}
	return sel, nil
}
