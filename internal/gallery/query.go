package gallery

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/model"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/provider"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/service"
)

const (
	statsBudget      = 3 * time.Second
	statsConcurrency = 3
)

type artworkCursor struct {
	query        model.Query
	includeStats bool
	limit        int
	page         service.BrowseCursor
	buffer       []model.Work
}

type userCursor struct {
	word  string
	limit int
	next  string
	users []model.User
}

var errCursor = errors.New("查询游标已失效，请重新发起查询。")

// ArtworkPage 是一次只读作品查询的结果。
type ArtworkPage struct {
	Source     string       `json:"source,omitempty"`
	Records    []model.Work `json:"records"`
	NextCursor string       `json:"next_cursor,omitempty"`
	Sampled    bool         `json:"sampled,omitempty"`
}

// SessionContext 描述当前会话生效的取图限制与可用能力。
type SessionContext struct {
	MaxCount              int          `json:"max_count"`
	ForwardThreshold      int          `json:"forward_threshold"`
	ImageQuality          string       `json:"image_quality"`
	AutoDowngradeOriginal bool         `json:"auto_downgrade_original"`
	AllowR18              bool         `json:"allow_r18"`
	ExcludeAI             bool         `json:"exclude_ai"`
	ExcludeManga          bool         `json:"exclude_manga"`
	StrictKeywords        bool         `json:"strict_keywords"`
	Sources               []string     `json:"sources"`
	Modes                 []model.Mode `json:"modes"`
}

// RecentArtworks 返回指定会话最近一次确认送达的作品副本。
func (g *Gallery) RecentArtworks(session string) []model.Work {
	return g.recent.get(session)
}

// RecentArtworksPage 返回当前会话最近一次确认送达的作品，按当前会话规则重新过滤，可选补查热度。
func (g *Gallery) RecentArtworksPage(c Conversation, limit int, includeStats bool) (ArtworkPage, error) {
	cfg, err := g.Config.Resolve(c.Config())
	if err != nil {
		return ArtworkPage{}, err
	}
	limit = clampLimit(limit)
	records := slices.DeleteFunc(g.RecentArtworks(c.Session()), func(w model.Work) bool { return !cfg.Search.Allows(w) })
	if len(records) > limit {
		records = records[:limit]
	}
	if includeStats && len(records) > 0 {
		g.enrichStats(c, records, cfg.Search.Preferred)
	}
	return ArtworkPage{Source: "recent", Records: records}, nil
}

// ContextInfo 返回当前会话生效的规则快照与可用图源能力。
func (g *Gallery) ContextInfo(c Conversation) (SessionContext, error) {
	cfg, err := g.Config.Resolve(c.Config())
	if err != nil {
		return SessionContext{}, err
	}
	sources, modes := g.Service.Available(cfg.Search)
	return SessionContext{
		MaxCount:              cfg.Search.Limit,
		ForwardThreshold:      cfg.Threshold,
		ImageQuality:          cfg.Search.Quality,
		AutoDowngradeOriginal: cfg.Search.AutoDowngradeOriginal,
		AllowR18:              cfg.Search.Adult,
		ExcludeAI:             cfg.Search.ExcludeAI,
		ExcludeManga:          cfg.Search.ExcludeManga,
		StrictKeywords:        cfg.Search.Strict,
		Sources:               sources,
		Modes:                 modes,
	}, nil
}

// SearchUsers 按关键词或游标搜索公开画师，返回符合会话安全规则的画师列表。
func (g *Gallery) SearchUsers(c Conversation, word, cursor string, limit int) ([]model.User, string, error) {
	cfg, err := g.Config.Resolve(c.Config())
	if err != nil {
		return nil, "", err
	}
	binding := cursorBinding{c.Session(), c.User()}
	state := userCursor{word: word, limit: limit}
	if cursor != "" {
		var ok bool
		state, ok = g.userCursors.take(cursor, binding)
		if !ok {
			return nil, "", errCursor
		}
		limit = state.limit
		state.users = slices.DeleteFunc(state.users, func(u model.User) bool { return !cfg.Search.AllowsUser(u) })
	}
	if cfg.Search.Rejects(model.Query{Tag: state.word}) {
		return nil, "", errors.New("画师关键词不符合当前内容安全要求。")
	}
	if len(state.users) == 0 && (cursor == "" || state.next != "") {
		users, next, err := g.Service.SearchUsers(c, state.word, state.next, cfg.Search)
		if err != nil {
			return nil, "", err
		}
		if next == state.next {
			next = ""
		}
		state.users, state.next = users, next
	}
	n := min(limit, len(state.users))
	users := slices.Clone(state.users[:n])
	state.users = slices.Clone(state.users[n:])
	var next string
	if len(state.users) > 0 || state.next != "" {
		next = g.userCursors.save(binding, state)
	}
	return users, next, nil
}

// GetUser 按画师 ID 查询公开身份，并应用会话安全规则。
func (g *Gallery) GetUser(c Conversation, userID string) (model.User, error) {
	cfg, err := g.Config.Resolve(c.Config())
	if err != nil {
		return model.User{}, err
	}
	return g.Service.GetUser(c, userID, cfg.Search)
}

// SearchArtworks 执行只读上游作品查询，不发图、不占去重。
func (g *Gallery) SearchArtworks(c Conversation, q model.Query, limit int, cursor string, includeStats bool) (ArtworkPage, error) {
	cfg, err := g.Config.Resolve(c.Config())
	if err != nil {
		return ArtworkPage{}, err
	}
	limit = clampLimit(limit)

	binding := cursorBinding{c.Session(), c.User()}
	var state artworkCursor
	if cursor != "" {
		var ok bool
		state, ok = g.artworkCursors.take(cursor, binding)
		if !ok {
			return ArtworkPage{}, errCursor
		}
		q = state.query
		includeStats = state.includeStats
		limit = state.limit
	} else {
		state = artworkCursor{query: q, includeStats: includeStats, limit: limit}
	}

	if cursor != "" && cfg.Search.Rejects(q) {
		return ArtworkPage{}, errCursor
	}
	state.buffer = slices.DeleteFunc(state.buffer, func(w model.Work) bool { return !cfg.Search.Allows(w) })
	if len(state.buffer) == 0 && (cursor == "" || state.page.Next != "") {
		works, err := g.Service.Browse(c, q, &state.page, cfg.Search)
		if err != nil {
			return ArtworkPage{}, err
		}
		state.buffer = works
	}
	n := min(limit, len(state.buffer))
	records := copyWorks(state.buffer[:n])
	state.buffer = slices.Clone(state.buffer[n:])
	page := ArtworkPage{Source: string(state.page.Source), Sampled: state.page.Sampled, Records: records}
	if len(state.buffer) > 0 || state.page.Next != "" {
		page.NextCursor = g.artworkCursors.save(binding, state)
	}
	if includeStats && len(records) > 0 {
		g.enrichStats(c, records, cfg.Search.Preferred)
	}
	return page, nil
}

func clampLimit(limit int) int {
	if limit < 1 {
		return 5
	}
	if limit > 20 {
		return 20
	}
	return limit
}

func (g *Gallery) enrichStats(ctx context.Context, records []model.Work, preferred provider.ID) {
	fetcher, ok := g.Service.StatsFetcher(preferred)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, statsBudget)
	defer cancel()
	sem := make(chan struct{}, statsConcurrency)
	var wg sync.WaitGroup
	for i := range records {
		if records[i].PID == "" || !fetcher.NeedsStats(records[i].Stats) {
			continue
		}
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				return
			}
			stats, err := fetcher.FetchStats(ctx, records[idx].PID)
			if err != nil {
				return
			}
			if known := records[idx].Stats; known != nil {
				stats.Likes = cmp.Or(known.Likes, stats.Likes)
				stats.Bookmarks = cmp.Or(known.Bookmarks, stats.Bookmarks)
				stats.Views = cmp.Or(known.Views, stats.Views)
			}
			records[idx].Stats = &stats
		}(i)
	}
	wg.Wait()
}
