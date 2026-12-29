package agent

import (
	"cmp"
	"math"
	"slices"
	"strings"

	"github.com/AlonaBot/AlonaBot/sdk/errcode"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/gallery"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/model"
)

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
	q, targets, err := in.QueryInput.parse(true)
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

// parseRead 解析只读作品查询参数。当 mode=recent 时返回 recent=true 且不生成上游查询。
func (in QueryInput) parseRead() (q model.Query, recent bool, err error) {
	if in.Mode == "recent" {
		if in.Targets != nil {
			return model.Query{}, false, errcode.InvalidArgument.New("只读查询不支持 targets，请使用 artwork_id 查询单件作品")
		}
		if err := in.validateMode("recent"); err != nil {
			return model.Query{}, false, err
		}
		return model.Query{}, true, nil
	}
	q, _, err = in.parse(false)
	return q, false, err
}

func (in QueryInput) parse(allowTargets bool) (model.Query, []model.ArtworkTarget, error) {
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

	if !allowTargets && in.Targets != nil {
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
		return model.Query{}, nil, errcode.InvalidArgument.New("mode=recent 仅支持只读作品查询")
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
