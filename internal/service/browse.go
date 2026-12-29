package service

import (
	"context"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/model"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/provider"
)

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
