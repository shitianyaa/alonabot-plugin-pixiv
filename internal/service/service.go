// Package service 按查询条件选择图源、过滤候选并下载图片。
//
// 它不依赖 AlonaBot SDK，也不认识具体的图源，所有差别都由 provider.Traits 描述。
package service

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strconv"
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

// Release 让会话可以再次收到 Collect 选中的作品，在图片没有发出时调用。
func (s *Service) Release(session string, w model.Work) { s.recent.release(session, w) }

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

func (s *Service) resolveAuthorSeed(ctx context.Context, q model.Query, cfg Options) (model.Query, provider.Provider, []model.Work, map[string]bool, error) {
	seedQuery := model.Query{
		Mode:      model.Artwork,
		PID:       q.SeedPID,
		Page:      max(q.SeedPage, 1),
		Quality:   q.Quality,
		Adult:     q.Adult,
		ExcludeAI: q.ExcludeAI,
	}
	src, batch, err := s.selectSource(ctx, seedQuery, cfg)
	if err != nil {
		return q, nil, nil, nil, err
	}
	if len(batch.Works) == 0 || !cfg.Allows(batch.Works[0]) {
		return q, nil, nil, nil, errNoMatch
	}
	seed := batch.Works[0]
	if seed.AuthorID == "" {
		return q, nil, nil, nil, errors.New("无法从种子作品获取画师信息。")
	}
	if q.AuthorID != "" && q.AuthorID != seed.AuthorID {
		return q, nil, nil, nil, errors.New("指定画师与种子作品作者不一致。")
	}
	q.AuthorID = seed.AuthorID
	seedTags := foldedTagSet(seed.Tags)
	var extraPages []model.Work
	if q.PreferSameArtworkPages && seed.Pages > 1 {
		for page := 1; page <= seed.Pages; page++ {
			if page == seedQuery.Page {
				continue
			}
			pq := seedQuery
			pq.Page = page
			pb, perr := fetch(ctx, src, pq, "", cfg.Timeout)
			if perr != nil || len(pb.Works) == 0 {
				continue
			}
			extraPages = append(extraPages, pb.Works[0])
		}
	}
	return q, src, extraPages, seedTags, nil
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

// Browse 只读查询一批已过滤的候选作品，不下载图片也不占用会话去重记录。
// 返回命中的图源 ID、过滤后的作品切片、下一页游标和是否为随机抽样（非固定分页）。
func (s *Service) Browse(ctx context.Context, q model.Query, cursor string, cfg Options) (provider.ID, []model.Work, string, bool, error) {
	if cfg.Rejects(q) {
		return "", nil, "", false, errNoMatch
	}
	q.Adult = cfg.Adult
	q.Quality = cfg.Quality
	q.ExcludeAI = cfg.ExcludeAI
	if q.Page < 1 {
		q.Page = 1
	}

	var seedPages []model.Work
	var seedTags map[string]bool
	var seedID provider.ID
	if cursor == "" && q.Mode == model.Author && q.SeedPID != "" {
		var seedSrc provider.Provider
		var err error
		q, seedSrc, seedPages, seedTags, err = s.resolveAuthorSeed(ctx, q, cfg)
		if err != nil {
			return "", nil, "", false, err
		}
		if seedSrc != nil {
			seedID = seedSrc.Traits().ID
		}
	}

	var src provider.Provider
	var b model.Batch
	var err error
	if cursor == "" {
		src, b, err = s.selectSource(ctx, q, cfg)
		if err != nil && len(seedPages) == 0 {
			return "", nil, "", false, err
		}
	} else {
		list, lerr := s.sourcesFor(q, cfg.Preferred)
		if lerr != nil {
			return "", nil, "", false, lerr
		}
		src = list[0]
		b, err = fetch(ctx, src, q, cursor, cfg.Timeout)
		if err != nil {
			return "", nil, "", false, err
		}
	}

	works := make([]model.Work, 0, len(seedPages)+len(b.Works))
	for _, w := range seedPages {
		if cfg.Allows(w) && (!q.Selection.Active() || w.Width <= 0 || w.Height <= 0 || q.Selection.Matches(w.Width, w.Height)) {
			works = append(works, w)
		}
	}
	mainWorks := make([]model.Work, 0, len(b.Works))
	for _, w := range b.Works {
		if q.Mode == model.Author && q.SeedPID != "" && w.PID == q.SeedPID {
			continue
		}
		if !cfg.Allows(w) || (q.Portrait && !w.Portrait()) {
			continue
		}
		if q.Selection.Active() && w.Width > 0 && w.Height > 0 && !q.Selection.Matches(w.Width, w.Height) {
			continue
		}
		mainWorks = append(mainWorks, w)
	}
	if q.Mode == model.Author && len(seedTags) > 0 && len(mainWorks) > 1 {
		slices.SortStableFunc(mainWorks, func(a, b model.Work) int {
			sa, sb := similarityScore(a.Tags, seedTags), similarityScore(b.Tags, seedTags)
			if sa > sb {
				return -1
			}
			if sa < sb {
				return 1
			}
			return 0
		})
	}
	works = append(works, mainWorks...)
	if src == nil {
		return seedID, works, "", false, nil
	}
	traits := src.Traits()
	return traits.ID, works, b.Next, !traits.Paged, nil
}

// Collect 返回最多 q.Count 张图片，调用方负责删除每张图片的临时文件。
//
// 找到至少一张时不返回错误，因此结果可能少于请求的张数。选中的作品会为 cfg.Session 占用，
// 直到调用 Release 或过期。错误文字可以直接展示给用户。
func (s *Service) Collect(ctx context.Context, q model.Query, cfg Options) ([]download.Picture, error) {
	if cfg.Rejects(q) {
		return nil, errNoMatch
	}
	q.Adult = cfg.Adult
	q.Quality = cfg.Quality
	q.ExcludeAI = cfg.ExcludeAI
	q.Count = min(q.Count, cfg.Limit)

	// 1. 留出发送和回复的时间，再选定图源。
	if deadline, ok := ctx.Deadline(); ok {
		var stop context.CancelFunc
		ctx, stop = context.WithDeadline(ctx, deadline.Add(-min(time.Second*3, time.Until(deadline)/5)))
		defer stop()
	}

	var seedSrc provider.Provider
	var seedPages []model.Work
	var seedTags map[string]bool
	var err error
	if q.Mode == model.Author && q.SeedPID != "" {
		q, seedSrc, seedPages, seedTags, err = s.resolveAuthorSeed(ctx, q, cfg)
		if err != nil {
			return nil, err
		}
	}

	src, b, err := s.selectSource(ctx, q, cfg)
	if err != nil && len(seedPages) == 0 {
		return nil, err
	}
	if err == nil && q.Mode == model.Author && len(seedTags) > 0 && len(b.Works) > 1 {
		filtered := make([]model.Work, 0, len(b.Works))
		for _, w := range b.Works {
			if w.PID != q.SeedPID {
				filtered = append(filtered, w)
			}
		}
		slices.SortStableFunc(filtered, func(a, b model.Work) int {
			sa, sb := similarityScore(a.Tags, seedTags), similarityScore(b.Tags, seedTags)
			if sa > sb {
				return -1
			}
			if sa < sb {
				return 1
			}
			return 0
		})
		b.Works = filtered
	}

	// 2. 逐个过滤并下载候选，直到数量足够。
	ctx, cancel := context.WithTimeout(ctx, cfg.Timeout*time.Duration(max(3, q.Count)))
	defer cancel()
	seen := map[string]bool{}
	var out []download.Picture
	var failed error
	repeated := false
	allowRepeat := q.Mode == model.Artwork
	dlOpts := download.Options{
		Timeout:               cfg.Timeout,
		MaxBytes:              cfg.MaxBytes,
		AutoDowngradeOriginal: cfg.AutoDowngradeOriginal,
		Selection:             q.Selection,
	}

	tryWork := func(w model.Work, traits provider.Traits, isExtraPage bool) bool {
		if q.Mode == model.Author && q.SeedPID != "" && !isExtraPage && w.PID == q.SeedPID {
			return true
		}
		key := w.PID
		if isExtraPage {
			key = w.PID + ":" + strconv.Itoa(w.Page)
		}
		if seen[key] || !cfg.Allows(w) || q.Portrait && !w.Portrait() {
			return true
		}
		if q.Selection.Active() && w.Width > 0 && w.Height > 0 && !q.Selection.Matches(w.Width, w.Height) {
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
			s.recent.release(cfg.Session, w)
			failed = e
		} else {
			out = append(out, pic)
			if len(out) >= q.Count {
				return false
			}
		}
		return len(seen) < maxAttempts
	}

	if seedSrc != nil {
		seedTraits := seedSrc.Traits()
		for _, w := range seedPages {
			if !tryWork(w, seedTraits, true) {
				return out, nil
			}
		}
	}
	if src != nil {
		traits := src.Traits()
		for w := range candidates(ctx, src, q, b, cfg.Timeout) {
			if !tryWork(w, traits, false) {
				return out, nil
			}
		}
	}

	// 3. 一张都没有时，说明最接近的原因。
	if len(out) > 0 {
		return out, nil
	}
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
