package service

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/model"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/provider"
)

type source struct {
	api provider.Provider
	id  provider.ID
}

func (s *Service) sources(q model.Query, cfg Options) ([]source, error) {
	l, p := source{s.Lolicon, provider.Lolicon}, source{s.Pixiv, provider.Pixiv}
	if q.Command != "p" || len(strings.Fields(q.Tag)) > 3 {
		if s.Pixiv == nil {
			if q.Command == "p" {
				return nil, errors.New("Lolicon 最多支持三个关键词。更多条件需要配置 Pixiv Token。")
			}
			return nil, errors.New("请先配置 Pixiv Token。")
		}
		return []source{p}, nil
	}
	if s.Pixiv == nil {
		return []source{l}, nil
	}
	if cfg.PixivFirst {
		return []source{p, l}, nil
	}
	return []source{l, p}, nil
}

func fetch(ctx context.Context, src source, q model.Query, cursor string, timeout time.Duration) (model.Batch, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	b, err := src.api.Fetch(ctx, q, cursor)
	if err == nil {
		shuffle(src.id, q, b.Works)
	}
	return b, err
}

var noMatch = errors.New("没有找到符合条件的可发图片。")

// selectSource commits to one provider as soon as it returns any candidates.
// Only initial failures or exhausted empty responses can change providers.
func (s *Service) selectSource(ctx context.Context, q model.Query, cfg Options) (source, model.Batch, error) {
	list, err := s.sources(q, cfg)
	if err != nil {
		return source{}, model.Batch{}, err
	}
	var last error
	for _, src := range list {
		if ctx.Err() != nil {
			break
		}
		b, err := fetch(ctx, src, q, "", cfg.Timeout)
		if err != nil {
			last = err
			continue
		}
		if len(b.Works) > 0 || b.Next != "" {
			return src, b, nil
		}
	}
	if last == nil {
		last = noMatch
	}
	return source{}, model.Batch{}, last
}
