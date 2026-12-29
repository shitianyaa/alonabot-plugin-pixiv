package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/model"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/provider"
)

// sourcesFor 返回能处理查询的图源，首选图源排在最前，其余保持登记顺序。
func (s *Service) sourcesFor(q model.Query, preferred provider.ID) ([]provider.Provider, error) {
	var list []provider.Provider
	maxTerms := 0
	for _, src := range s.Sources {
		switch t := src.Traits(); {
		case !t.Supports(q):
			if q.Mode == model.Search && slices.Contains(t.Modes, q.Mode) {
				maxTerms = max(maxTerms, t.MaxTerms)
			}
		case t.ID == preferred:
			list = slices.Insert(list, 0, src)
		default:
			list = append(list, src)
		}
	}
	if len(list) > 0 {
		return list, nil
	}
	if maxTerms > 0 && len(strings.Fields(q.Tag)) > maxTerms && !q.HasSearchOptions() {
		return nil, fmt.Errorf("当前图源最多支持 %d 个关键词。%w", maxTerms, provider.ErrAuthRequired)
	}
	return nil, provider.ErrAuthRequired
}

// fetch 在 timeout 内向图源取一批候选。固定顺序的搜索结果会被打乱，避免总是得到同样的图。
func fetch(ctx context.Context, src provider.Provider, q model.Query, cursor string, timeout time.Duration) (model.Batch, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	b, err := src.Fetch(ctx, q, cursor)
	if err == nil && q.Mode == model.Search && src.Traits().Paged {
		shuffle(b.Works)
	}
	return b, err
}

// selectSource 选定第一个有候选的图源，并返回它的第一批结果。
// 只有请求失败或确实没有结果时才换下一个图源，选定后不再更换。
func (s *Service) selectSource(ctx context.Context, q model.Query, cfg Options) (provider.Provider, model.Batch, error) {
	list, err := s.sourcesFor(q, cfg.Preferred)
	if err != nil {
		return nil, model.Batch{}, err
	}
	last := errNoMatch

	for _, src := range list {
		if ctx.Err() != nil {
			return nil, model.Batch{}, errors.New("取图超时，请稍后再试。")
		}
		sourceID := string(src.Traits().ID)
		b, err := fetch(ctx, src, q, "", cfg.Timeout)
		if err != nil {
			slog.Warn("Image source fetch failed", "source", sourceID, "mode", string(q.Mode), "error", err)
			if last == errNoMatch || !errors.Is(err, provider.ErrAuthRequired) {
				last = err
			}
			continue
		}
		if len(b.Works) > 0 || b.Next != "" {
			slog.Debug("Selected image source", "source", sourceID, "mode", string(q.Mode), "candidates", len(b.Works), "has_next", b.Next != "")
			return src, b, nil
		}
		slog.Info("Image source returned no candidates", "source", sourceID, "mode", string(q.Mode))
	}
	return nil, model.Batch{}, last
}
