package service

import (
	"cmp"
	"context"
	"errors"
	"slices"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/filter"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/model"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/provider"
)

var genericSimilarityTags = map[string]bool{
	"女の子": true, "オリジナル": true, "イラスト": true, "r-15": true, "r-18": true,
	"aiイラスト": true, "ai生成": true, "ai": true, "girl": true, "original": true,
	"illustration": true, "digital": true, "fanart": true, "anime": true,
	"cute": true, "wallpaper": true, "壁紙": true,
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
