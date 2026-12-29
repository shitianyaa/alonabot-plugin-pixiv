// Package service 按查询条件选择图源、过滤候选并下载图片。
//
// 它不依赖 AlonaBot SDK，也不认识具体的图源，所有差别都由 provider.Traits 描述。
package service

import (
	"context"
	"errors"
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

// errNoMatch 展示给用户，表示候选都不符合规则。
var errNoMatch = errors.New("没有找到符合条件的可发图片。")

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

func matches(w model.Work, q model.Query, cfg Options) bool {
	return cfg.Allows(w) && (!q.Portrait || w.Portrait()) &&
		(!q.Selection.Active() || w.Width <= 0 || w.Height <= 0 || q.Selection.Matches(w.Width, w.Height))
}
