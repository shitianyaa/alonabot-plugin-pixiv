// Package service 按查询条件选择图源、过滤候选并下载图片。
//
// 它不依赖 AlonaBot SDK，也不认识具体的图源，所有差别都由 provider.Traits 描述。
package service

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"time"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/download"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/filter"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/model"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/provider"
)

// Service 从多个图源取图，可以并发使用。
type Service struct {
	Sources    []provider.Provider // 没有首选图源时按顺序尝试。
	Downloader download.Downloader
	recent     recent
}

// Options 是一次取图适用的规则和限制，已合并全局和会话设置。
type Options struct {
	filter.Policy
	Session               string // 会话标识，用来跳过最近发过的作品，为空时不跳过。
	Limit                 int    // 单次张数上限。
	Timeout               time.Duration
	Preferred             provider.ID // 优先使用的图源。
	Quality               string
	MaxBytes              int64 // 单图大小上限，0 表示只使用下载器的保护上限。
	AutoDowngradeOriginal bool  // 原图超限时允许降档到 FallbackURL。
}

// maxAttempts 是一次请求最多尝试下载的作品数量。
const maxAttempts = 20

// errNoMatch 展示给用户，表示候选都不符合规则。
var errNoMatch = errors.New("没有找到符合条件的可发图片。")

var genericSimilarityTags = map[string]bool{
	"女の子": true, "オリジナル": true, "イラスト": true, "r-15": true, "r-18": true,
	"aiイラスト": true, "ai生成": true, "ai": true, "girl": true, "original": true,
	"illustration": true, "digital": true, "fanart": true, "anime": true,
	"cute": true, "wallpaper": true, "壁紙": true,
}

// Exclude 返回同时跳过 pids 的选项，不修改原来的选项。
func (o Options) Exclude(pids []string) Options {
	blocked := make(map[string]bool, len(o.Blocked)+len(pids))
	maps.Copy(blocked, o.Blocked)
	for _, pid := range pids {
		blocked[pid] = true
	}
	o.Blocked = blocked
	return o
}

// Reload 重新下载以前找到的作品，from 是它来自的图源。作品不符合当前规则时返回错误。
func (s *Service) Reload(ctx context.Context, w model.Work, from provider.ID, cfg Options) (download.Picture, error) {
	i := slices.IndexFunc(s.Sources, func(p provider.Provider) bool { return p.Traits().ID == from })
	if i < 0 || !cfg.Allows(w) {
		return download.Picture{}, errNoMatch
	}
	return s.Downloader.Download(ctx, w, s.Sources[i].Traits(), download.Options{
		Timeout:               cfg.Timeout,
		MaxBytes:              cfg.MaxBytes,
		AutoDowngradeOriginal: cfg.AutoDowngradeOriginal,
	})
}

// Finish 结束本次占用。确认送达或状态未知时保留十分钟，明确未发出时仅撤销本次占用。
func (s *Service) Finish(session string, w model.Work, keep bool) { s.recent.finish(session, w, keep) }

// SearchUsers 使用支持画师查询的图源搜索公开画师，并按内容规则过滤结果。
func (s *Service) SearchUsers(ctx context.Context, word, cursor string, cfg Options) ([]model.User, string, error) {
	searcher, err := s.userSearcher(cfg.Preferred)
	if err != nil {
		return nil, "", err
	}
	ctx, cancel := context.WithTimeout(ctx, cfg.Timeout)
	defer cancel()
	users, next, err := searcher.SearchUsers(ctx, word, cursor)
	if err != nil {
		return nil, "", err
	}
	filtered := make([]model.User, 0, len(users))
	for _, u := range users {
		if cfg.AllowsUser(u) {
			filtered = append(filtered, u)
		}
	}
	return filtered, next, nil
}

// GetUser 查询指定画师的公开身份，并按内容规则过滤结果。
func (s *Service) GetUser(ctx context.Context, userID string, cfg Options) (model.User, error) {
	searcher, err := s.userSearcher(cfg.Preferred)
	if err != nil {
		return model.User{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, cfg.Timeout)
	defer cancel()
	user, err := searcher.GetUser(ctx, userID)
	if err != nil {
		return model.User{}, err
	}
	if !cfg.AllowsUser(user) {
		return model.User{}, errors.New("该画师信息不符合当前内容安全要求。")
	}
	return user, nil
}

// FetchStats 使用支持热度补查的图源查询单部作品的公开互动统计。
func (s *Service) FetchStats(ctx context.Context, pid string, timeout time.Duration) (model.Stats, error) {
	for _, src := range s.Sources {
		if fetcher, ok := src.(provider.StatsFetcher); ok {
			callCtx, cancel := context.WithTimeout(ctx, timeout)
			defer cancel()
			return fetcher.FetchStats(callCtx, pid)
		}
	}
	return model.Stats{}, errors.New("当前没有可用的热度统计数据源。")
}

func (s *Service) userSearcher(preferred provider.ID) (provider.UserSearcher, error) {
	var fallback provider.UserSearcher
	for _, src := range s.Sources {
		searcher, ok := src.(provider.UserSearcher)
		if !ok {
			continue
		}
		if src.Traits().ID == preferred {
			return searcher, nil
		}
		if fallback == nil {
			fallback = searcher
		}
	}
	if fallback != nil {
		return fallback, nil
	}
	return nil, provider.ErrAuthRequired
}

func foldedTagSet(tags []string) map[string]bool {
	out := make(map[string]bool, len(tags))
	for _, t := range tags {
		if f := filter.Fold(t); f != "" {
			out[f] = true
		}
	}
	return out
}

func similarityScore(tags []string, seedTags map[string]bool) float64 {
	if len(seedTags) == 0 {
		return 0
	}
	score := 0.0
	for tag := range foldedTagSet(tags) {
		if !seedTags[tag] {
			continue
		}
		if genericSimilarityTags[tag] {
			score += 0.25
		} else {
			score += 1.0
		}
	}
	return score
}

// seed 解析画师，并复用作品详情已经提供的其他页。
func (s *Service) seed(ctx context.Context, q *model.Query, cfg Options) (provider.Traits, []model.Work, error) {
	if q.Mode != model.Author || q.SeedPID == "" {
		return provider.Traits{}, nil, nil
	}
	if _, err := s.sourcesFor(*q, cfg.Preferred); err != nil {
		return provider.Traits{}, nil, err
	}
	detail := model.Query{
		Mode: model.Artwork, PID: q.SeedPID, Page: max(q.SeedPage, 1),
		Quality: q.Quality, Adult: q.Adult, ExcludeAI: q.ExcludeAI,
		PreferSameArtworkPages: q.PreferSameArtworkPages,
	}
	src, b, err := s.selectSource(ctx, detail, cfg)
	if err != nil {
		return provider.Traits{}, nil, err
	}
	if len(b.Works) == 0 || !cfg.Allows(b.Works[0]) {
		return provider.Traits{}, nil, errNoMatch
	}
	seed := b.Works[0]
	if seed.PID != detail.PID || seed.Page != detail.Page || !model.ValidID(seed.AuthorID) {
		return provider.Traits{}, nil, provider.ErrPage
	}
	if q.AuthorID != "" && q.AuthorID != seed.AuthorID {
		return provider.Traits{}, nil, errors.New("指定画师与种子作品作者不一致。")
	}
	q.AuthorID = seed.AuthorID
	pages := b.Works[:1]
	if q.PreferSameArtworkPages {
		for _, w := range b.Works[1:] {
			if w.PID == seed.PID && w.Page != seed.Page && w.AuthorID == seed.AuthorID {
				pages = append(pages, w)
			}
		}
	}
	return src.Traits(), pages, nil
}

func matches(w model.Work, q model.Query, cfg Options) bool {
	return cfg.Allows(w) && (!q.Portrait || w.Portrait()) &&
		(!q.Selection.Active() || w.Width <= 0 || w.Height <= 0 || q.Selection.Matches(w.Width, w.Height))
}

// orderAuthor 在每一批画师作品中排除种子，再按相似度稳定排序。
func orderAuthor(works []model.Work, seed model.Work) []model.Work {
	if seed.PID == "" {
		return works
	}
	works = slices.DeleteFunc(works, func(w model.Work) bool { return w.PID == seed.PID })
	tags := foldedTagSet(seed.Tags)
	slices.SortStableFunc(works, func(a, b model.Work) int {
		return cmp.Compare(similarityScore(b.Tags, tags), similarityScore(a.Tags, tags))
	})
	return works
}

// Available 返回当前配置的图源 ID 列表及所有受支持的取图模式（去重）。
func (s *Service) Available(cfg Options) ([]string, []model.Mode) {
	sources := make([]string, 0, len(s.Sources))
	modeSet := make(map[model.Mode]bool)
	var modes []model.Mode
	for _, src := range s.Sources {
		t := src.Traits()
		if len(t.Modes) == 0 {
			continue
		}
		id := string(t.ID)
		if t.ID == cfg.Preferred {
			sources = slices.Insert(sources, 0, id)
		} else {
			sources = append(sources, id)
		}
		for _, m := range t.Modes {
			if !modeSet[m] {
				modeSet[m] = true
				modes = append(modes, m)
			}
		}
	}
	return sources, modes
}

// BrowseCursor 保存只读查询选定的图源、下一页位置与种子作品。零值从首页开始。
type BrowseCursor struct {
	Source  provider.ID
	Next    string
	Sampled bool
	seed    model.Work
}

// Browse 只读查询一批候选，成功后更新游标。仅有后续页时允许返回空批次。
func (s *Service) Browse(ctx context.Context, q model.Query, cur *BrowseCursor, cfg Options) ([]model.Work, error) {
	if cfg.Rejects(q) {
		return nil, errNoMatch
	}
	ctx, cancel := context.WithTimeout(ctx, cfg.Timeout)
	defer cancel()
	q.Adult, q.Quality, q.ExcludeAI = cfg.Adult, cfg.Quality, cfg.ExcludeAI
	q.Page = max(q.Page, 1)
	seed := cur.seed
	var works []model.Work
	var src provider.Provider
	var b model.Batch
	var err error
	if cur.Next == "" {
		traits, pages, e := s.seed(ctx, &q, cfg)
		if e != nil {
			return nil, e
		}
		if len(pages) > 0 {
			seed = pages[0]
			for _, w := range pages[1:] {
				if matches(w, q, cfg) {
					works = append(works, w)
				}
			}
		}
		src, b, err = s.selectSource(ctx, q, cfg)
		if err != nil && len(works) > 0 {
			*cur = BrowseCursor{Source: traits.ID}
			return works, nil
		}
	} else {
		if seed.PID != "" {
			if !cfg.Allows(seed) {
				return nil, errNoMatch
			}
			q.AuthorID = seed.AuthorID
		}
		for _, p := range s.Sources {
			if p.Traits().ID == cur.Source && p.Traits().Supports(q) {
				src = p
				break
			}
		}
		if src == nil {
			return nil, provider.ErrAPI
		}
		b, err = fetch(ctx, src, q, cur.Next, cfg.Timeout)
		if b.Next == cur.Next {
			b.Next = ""
		}
	}
	if err != nil {
		return nil, err
	}
	for _, w := range orderAuthor(b.Works, seed) {
		if matches(w, q, cfg) {
			works = append(works, w)
		}
	}
	if len(works) == 0 && b.Next == "" {
		return nil, errNoMatch
	}
	t := src.Traits()
	*cur = BrowseCursor{Source: t.ID, Sampled: !t.Paged, Next: b.Next, seed: seed}
	return works, nil
}

// CollectTargets 按顺序收集已去重的指定页，所有目标共用一次收集预算。
// targets 为空时直接执行 q。文件与会话占用的处理同 Collect。
func (s *Service) CollectTargets(c context.Context, q model.Query, targets []model.ArtworkTarget, cfg Options) ([]download.Picture, error) {
	if len(targets) == 0 {
		return s.Collect(c, q, cfg)
	}
	limit := min(len(targets), cfg.Limit)
	if limit < 1 {
		return nil, errNoMatch
	}
	var pics []download.Picture
	lastErr := errNoMatch
	ctx, cancel := collectionContext(c, cfg.Timeout, limit)
	defer cancel()
	for _, target := range targets[:limit] {
		if ctx.Err() != nil {
			lastErr = errors.New("取图超时，请稍后再试。")
			break
		}
		tq := model.Query{
			Mode:      model.Artwork,
			PID:       target.PID,
			Page:      max(target.Page, 1),
			Count:     1,
			Selection: q.Selection,
		}
		got, err := s.collect(ctx, tq, cfg)
		if err != nil {
			lastErr = err
			continue
		}
		pics = append(pics, got...)
	}
	if len(pics) == 0 {
		return nil, lastErr
	}
	return pics, nil
}

// Collect 返回最多 q.Count 张图片，调用方负责删除每张图片的临时文件。
//
// 找到至少一张时不返回错误，因此结果可能少于请求的张数。选中的作品会为 cfg.Session 占用，
// 调用方须逐张调用 Finish。错误文字可以直接展示给用户。
func (s *Service) Collect(ctx context.Context, q model.Query, cfg Options) ([]download.Picture, error) {
	ctx, cancel := collectionContext(ctx, cfg.Timeout, min(q.Count, cfg.Limit))
	defer cancel()
	return s.collect(ctx, q, cfg)
}

func (s *Service) collect(ctx context.Context, q model.Query, cfg Options) ([]download.Picture, error) {
	start := time.Now()
	if cfg.Rejects(q) {
		slog.Info("Image query rejected by content filter", "mode", string(q.Mode))
		return nil, errNoMatch
	}
	q.Adult = cfg.Adult
	q.Quality = cfg.Quality
	q.ExcludeAI = cfg.ExcludeAI
	q.Count = min(q.Count, cfg.Limit)

	if q.Count < 1 {
		return nil, errNoMatch
	}
	// 种子、翻页与下载共用总预算。为上层发送预留时间。
	seedTraits, pages, err := s.seed(ctx, &q, cfg)
	if err != nil {
		return nil, err
	}
	var seed model.Work
	if len(pages) > 0 {
		seed = pages[0]
	}

	seen := map[model.ArtworkTarget]bool{}
	var out []download.Picture
	var failed error
	repeated := false
	filtered := 0
	allowRepeat := q.Mode == model.Artwork
	dlOpts := download.Options{
		Timeout:               cfg.Timeout,
		MaxBytes:              cfg.MaxBytes,
		AutoDowngradeOriginal: cfg.AutoDowngradeOriginal,
		Selection:             q.Selection,
	}

	tryWork := func(w model.Work, traits provider.Traits, isExtraPage bool) bool {
		if ctx.Err() != nil {
			return false
		}
		key := model.ArtworkTarget{PID: w.PID}
		if isExtraPage {
			key.Page = w.Page
		}
		if seen[key] {
			return true
		}
		if !matches(w, q, cfg) {
			filtered++
			return true
		}
		// 用户指定的作品随时可以再次发送。
		if cfg.Session != "" && !s.recent.claim(cfg.Session, w, allowRepeat) {
			repeated = true
			return true
		}
		seen[key] = true
		pic, e := s.Downloader.Download(ctx, w, traits, dlOpts)
		if e != nil {
			s.Finish(cfg.Session, w, false)
			failed = e
		} else {
			out = append(out, pic)
			if len(out) >= q.Count {
				return false
			}
		}
		return len(seen) < maxAttempts
	}

	if len(pages) > 0 {
		for _, w := range pages[1:] {
			if !tryWork(w, seedTraits, true) {
				break
			}
		}
	}
	if len(out) < q.Count && len(seen) < maxAttempts && ctx.Err() == nil {
		src, b, err := s.selectSource(ctx, q, cfg)
		if err != nil {
			if failed == nil && (!repeated || err != errNoMatch) {
				failed = err
			}
		} else {
			traits := src.Traits()
			for w, err := range candidates(ctx, src, q, b, cfg.Timeout, seed) {
				if err != nil {
					failed = err
					break
				}
				if !tryWork(w, traits, false) {
					break
				}
			}
		}
	}

	// 一张都没有时，说明最接近的原因。
	if len(out) > 0 {
		slog.Info("Collected images for delivery",
			"mode", string(q.Mode), "requested", q.Count, "collected", len(out),
			"attempts", len(seen), "filtered", filtered, "elapsed_ms", time.Since(start).Milliseconds())
		return out, nil
	}
	slog.Warn("Image collection produced no sendable images",
		"mode", string(q.Mode), "requested", q.Count, "attempts", len(seen),
		"filtered", filtered, "repeated", repeated, "ctx_err", ctx.Err() != nil,
		"failed", failed, "elapsed_ms", time.Since(start).Milliseconds())
	if ctx.Err() != nil {
		return nil, errors.New("取图超时，请稍后再试。")
	}
	if failed != nil {
		return nil, failed
	}
	if repeated {
		return nil, errors.New("符合条件的图片最近十分钟都发过了，请换个关键词或稍后再试。")
	}
	return nil, errNoMatch
}

// collectionContext 为收集过程设置总时限，同时为上传与平台发图预留足够时间。
func collectionContext(ctx context.Context, timeout time.Duration, count int) (context.Context, context.CancelFunc) {
	budget := timeout * time.Duration(max(3, count))
	if d, ok := ctx.Deadline(); ok {
		left := time.Until(d)
		reserve := min(10*time.Second, max(3*time.Second, left/3))
		if left <= reserve {
			reserve = left / 2
		}
		budget = min(budget, max(left-reserve, time.Second))
	}
	return context.WithTimeout(ctx, budget)
}
