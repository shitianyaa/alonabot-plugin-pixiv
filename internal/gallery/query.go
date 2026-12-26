package gallery

import (
	"context"
	"crypto/rand"
	"errors"
	"maps"
	"sync"
	"time"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/model"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/provider"
)

const (
	recentSessionLimit = 128
	cursorLimit        = 128
	cursorTTL          = 10 * time.Minute
	statsBudget        = 3 * time.Second
	statsConcurrency   = 3
)

type cursorState struct {
	binding      string
	query        model.Query
	includeStats bool
	limit        int
	next         string
	buffer       []model.Work
	source       string
	sampled      bool
	expires      time.Time
}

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
	copied := make([]model.Work, len(works))
	copy(copied, works)
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.recent == nil {
		g.recent = make(map[string][]model.Work)
	}
	if len(g.recent) >= recentSessionLimit {
		clear(g.recent)
	}
	g.recent[session] = copied
}

// RecentArtworks 返回指定会话最近一次成功发送的作品摘要副本。
func (g *Gallery) RecentArtworks(session string) []model.Work {
	if session == "" {
		return nil
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	src := g.recent[session]
	if len(src) == 0 {
		return nil
	}
	out := make([]model.Work, len(src))
	copy(out, src)
	return out
}

func (g *Gallery) saveCursor(state *cursorState) string {
	now := time.Now()
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.cursors == nil {
		g.cursors = make(map[string]*cursorState)
	}
	maps.DeleteFunc(g.cursors, func(_ string, s *cursorState) bool { return now.After(s.expires) })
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
	g.cursors[token] = state
	return token
}

func (g *Gallery) takeCursor(token, binding string) (*cursorState, bool) {
	now := time.Now()
	g.mu.Lock()
	defer g.mu.Unlock()
	state, ok := g.cursors[token]
	if !ok || now.After(state.expires) || state.binding != binding {
		if ok && now.After(state.expires) {
			delete(g.cursors, token)
		}
		return nil, false
	}
	delete(g.cursors, token)
	return state, true
}

// ContextInfo 返回当前会话生效的规则快照与可用图源能力，不读取余额。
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
	users, next, err := g.Service.SearchUsers(c, word, cursor, cfg.Search)
	if err != nil {
		return nil, "", err
	}
	if limit > 0 && len(users) > limit {
		users = users[:limit]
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

// SearchArtworks 执行只读作品查询（含 recent 会话最近发送反查），不发图、不扣费、不占去重。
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
		records := g.RecentArtworks(c.Session())
		if len(records) > limit {
			records = records[:limit]
		}
		if includeStats {
			g.enrichStats(c, records)
		}
		return ArtworkPage{Source: "recent", Records: records}, nil
	}

	binding := c.Session() + "|" + c.User()
	var state *cursorState
	if cursor != "" {
		var ok bool
		state, ok = g.takeCursor(cursor, binding)
		if !ok {
			return ArtworkPage{}, errors.New("查询游标已失效，请重新发起查询。")
		}
		q = state.query
		includeStats = state.includeStats
		limit = state.limit
	} else {
		state = &cursorState{binding: binding, query: q, includeStats: includeStats, limit: limit}
	}

	var srcID provider.ID
	if len(state.buffer) < limit && (cursor == "" || state.next != "") {
		var works []model.Work
		var next string
		var sampled bool
		srcID, works, next, sampled, err = g.Service.Browse(c, q, state.next, cfg.Search)
		if err != nil {
			return ArtworkPage{}, err
		}
		if srcID != "" {
			state.source = string(srcID)
		}
		state.buffer = append(state.buffer, works...)
		state.next = next
		state.sampled = sampled
	}

	n := min(limit, len(state.buffer))
	records := make([]model.Work, n)
	copy(records, state.buffer[:n])
	state.buffer = state.buffer[n:]

	var nextCursor string
	if len(state.buffer) > 0 || state.next != "" {
		nextCursor = g.saveCursor(state)
	}
	if includeStats && len(records) > 0 {
		g.enrichStats(c, records)
	}
	return ArtworkPage{
		Source:     state.source,
		Records:    records,
		NextCursor: nextCursor,
		Sampled:    state.sampled,
	}, nil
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
