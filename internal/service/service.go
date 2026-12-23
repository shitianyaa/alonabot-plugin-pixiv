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
	Session   string // 会话标识，用来跳过最近发过的作品，为空时不跳过。
	Limit     int    // 单次张数上限。
	Timeout   time.Duration
	Preferred provider.ID // 优先使用的图源。
	Quality   string
	MaxBytes  int64 // 单图大小上限，0 表示只使用下载器的保护上限。
}

// maxAttempts 是一次请求最多尝试下载的作品数量。
const maxAttempts = 20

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
	return s.Downloader.Download(ctx, w, s.Sources[i].Traits(), cfg.Timeout, cfg.MaxBytes)
}

// Release 让会话可以再次收到 Collect 选中的作品，在图片没有发出时调用。
func (s *Service) Release(session string, w model.Work) { s.recent.release(session, w) }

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
	src, b, err := s.selectSource(ctx, q, cfg)
	if err != nil {
		return nil, err
	}

	// 2. 逐个过滤并下载候选，直到数量足够。
	ctx, cancel := context.WithTimeout(ctx, cfg.Timeout*time.Duration(max(3, q.Count)))
	defer cancel()
	seen := map[string]bool{}
	var out []download.Picture
	var failed error
	repeated := false
	for w := range candidates(ctx, src, q, b, cfg.Timeout) {
		if seen[w.PID] || !cfg.Allows(w) || q.Portrait && !w.Portrait() {
			continue
		}
		// 用户指定的作品随时可以再次发送。
		if cfg.Session != "" && !s.recent.claim(cfg.Session, w, q.Mode == model.Artwork) {
			repeated = true
			continue
		}
		seen[w.PID] = true
		pic, e := s.Downloader.Download(ctx, w, src.Traits(), cfg.Timeout, cfg.MaxBytes)
		if e != nil {
			s.recent.release(cfg.Session, w)
			failed = e
		} else {
			out = append(out, pic)
			if len(out) >= q.Count {
				return out, nil
			}
		}
		if len(seen) >= maxAttempts {
			break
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
