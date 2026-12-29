package gallery

import (
	"context"
	"crypto/rand"
	"errors"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/model"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/service"
)

const (
	recentSessionLimit = 128
	cursorLimit        = 128
	cursorTTL          = 10 * time.Minute
	statsBudget        = 3 * time.Second
	statsConcurrency   = 3
)

type cursorBinding struct {
	session, user string
	users         bool
}

type cursorState struct {
	binding      cursorBinding
	query        model.Query
	includeStats bool
	limit        int
	page         service.BrowseCursor
	buffer       []model.Work
	word         string
	users        []model.User
	expires      time.Time
}

type recentEntry struct {
	works []model.Work
	at    time.Time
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

func (g *Gallery) recordRecent(session string, works []model.Work) {
	if session == "" || len(works) == 0 {
		return
	}
	copied := copyWorks(works)
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.recent == nil {
		g.recent = make(map[string]recentEntry)
	}
	if _, ok := g.recent[session]; !ok && len(g.recent) >= recentSessionLimit {
		var oldest string
		for k, v := range g.recent {
			if oldest == "" || v.at.Before(g.recent[oldest].at) {
				oldest = k
			}
		}
		delete(g.recent, oldest)
	}
	g.recent[session] = recentEntry{copied, time.Now()}
}

func copyWorks(works []model.Work) []model.Work {
	out := slices.Clone(works)
	for i, w := range out {
		out[i].Tags = slices.Clone(w.Tags)
		if w.Stats != nil {
			stats := *w.Stats
			for _, v := range []**int{&stats.Likes, &stats.Bookmarks, &stats.Views} {
				if *v != nil {
					n := **v
					*v = &n
				}
			}
			out[i].Stats = &stats
		}
	}
	return out
}

// RecentArtworks 返回指定会话最近一次确认送达的作品副本。
func (g *Gallery) RecentArtworks(session string) []model.Work {
	g.mu.Lock()
	src := g.recent[session].works
	g.mu.Unlock()
	return copyWorks(src)
}

func (g *Gallery) saveCursor(state cursorState) string {
	now := time.Now()
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.cursors == nil {
		g.cursors = make(map[string]*cursorState)
	}
	maps.DeleteFunc(g.cursors, func(_ string, s *cursorState) bool { return !now.Before(s.expires) })
	if len(g.cursors) >= cursorLimit {
		for k := range g.cursors {
			delete(g.cursors, k)
			if len(g.cursors) < cursorLimit {
				break
			}
		}
	}
	token := rand.Text()
	state.expires = now.Add(cursorTTL)
	g.cursors[token] = &state
	return token
}

func (g *Gallery) takeCursor(token string, binding cursorBinding) (*cursorState, bool) {
	now := time.Now()
	g.mu.Lock()
	defer g.mu.Unlock()
	state, ok := g.cursors[token]
	if !ok || !now.Before(state.expires) || state.binding != binding {
		if ok && !now.Before(state.expires) {
			delete(g.cursors, token)
		}
		return nil, false
	}
	delete(g.cursors, token)
	return state, true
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
	binding := cursorBinding{c.Session(), c.User(), true}
	state := &cursorState{binding: binding, word: word, limit: limit}
	if cursor != "" {
		var ok bool
		state, ok = g.takeCursor(cursor, binding)
		if !ok {
			return nil, "", errCursor
		}
		limit = state.limit
		state.users = slices.DeleteFunc(state.users, func(u model.User) bool { return !cfg.Search.AllowsUser(u) })
	}
	if cfg.Search.Rejects(model.Query{Tag: state.word}) {
		return nil, "", errors.New("画师关键词不符合当前内容安全要求。")
	}
	if len(state.users) == 0 && (cursor == "" || state.page.Next != "") {
		users, next, err := g.Service.SearchUsers(c, state.word, state.page.Next, cfg.Search)
		if err != nil {
			return nil, "", err
		}
		if next == state.page.Next {
			next = ""
		}
		state.users, state.page.Next = users, next
	}
	n := min(limit, len(state.users))
	users := slices.Clone(state.users[:n])
	state.users = slices.Clone(state.users[n:])
	var next string
	if len(state.users) > 0 || state.page.Next != "" {
		next = g.saveCursor(*state)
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

// SearchArtworks 执行只读作品查询（含 recent 会话最近发送反查），不发图、不占去重。
func (g *Gallery) SearchArtworks(c Conversation, q model.Query, limit int, cursor string, includeStats bool) (ArtworkPage, error) {
	cfg, err := g.Config.Resolve(c.Config())
	if err != nil {
		return ArtworkPage{}, err
	}
	if limit < 1 {
		limit = 5
	}
	if limit > 20 {
		limit = 20
	}
	if q.Mode == "recent" {
		records := slices.DeleteFunc(g.RecentArtworks(c.Session()), func(w model.Work) bool { return !cfg.Search.Allows(w) })
		if len(records) > limit {
			records = records[:limit]
		}
		if includeStats {
			g.enrichStats(c, records)
		}
		return ArtworkPage{Source: "recent", Records: records}, nil
	}

	binding := cursorBinding{c.Session(), c.User(), false}
	var state *cursorState
	if cursor != "" {
		var ok bool
		state, ok = g.takeCursor(cursor, binding)
		if !ok {
			return ArtworkPage{}, errCursor
		}
		q = state.query
		includeStats = state.includeStats
		limit = state.limit
	} else {
		state = &cursorState{binding: binding, query: q, includeStats: includeStats, limit: limit}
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
		page.NextCursor = g.saveCursor(*state)
	}
	if includeStats && len(records) > 0 {
		g.enrichStats(c, records)
	}
	return page, nil
}

func (g *Gallery) enrichStats(ctx context.Context, records []model.Work) {
	ctx, cancel := context.WithTimeout(ctx, statsBudget)
	defer cancel()
	sem := make(chan struct{}, statsConcurrency)
	var wg sync.WaitGroup
	for i := range records {
		if records[i].Stats != nil && records[i].Stats.Likes != nil && records[i].Stats.Bookmarks != nil && records[i].Stats.Views != nil {
			continue
		}
		if records[i].PID == "" {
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
			stats, err := g.Service.FetchStats(ctx, records[idx].PID, statsBudget)
			if err != nil {
				return
			}
			merged := model.Stats{}
			if records[idx].Stats != nil {
				merged = *records[idx].Stats
			}
			if merged.Likes == nil {
				merged.Likes = stats.Likes
			}
			if merged.Bookmarks == nil {
				merged.Bookmarks = stats.Bookmarks
			}
			if merged.Views == nil {
				merged.Views = stats.Views
			}
			records[idx].Stats = &merged
		}(i)
	}
	wg.Wait()
}
