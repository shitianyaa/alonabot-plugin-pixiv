package service

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/download"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/model"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/provider"
)

// maxAttempts 是一次请求最多尝试下载的作品数量。
const maxAttempts = 20

// CollectTargets 按顺序收集已去重的指定页，所有目标共用一次收集预算。
// targets 为空时直接执行 q。文件与会话占用的处理同 Collect。
func (s *Service) CollectTargets(c context.Context, q model.Query, targets []model.ArtworkTarget, cfg Options) ([]download.Picture, error) {
	if len(targets) == 0 {
		return s.Collect(c, q, cfg)
	}
	limit := min(len(targets), cfg.Limit)
	if limit < 1 {
		return nil, errNoMatch
	}
	var pics []download.Picture
	lastErr := errNoMatch
	ctx, cancel := collectionContext(c, cfg.Timeout, limit)
	defer cancel()
	for _, target := range targets[:limit] {
		if ctx.Err() != nil {
			lastErr = errors.New("取图超时，请稍后再试。")
			break
		}
		tq := model.Query{
			Mode:      model.Artwork,
			PID:       target.PID,
			Page:      max(target.Page, 1),
			Count:     1,
			Selection: q.Selection,
		}
		got, err := s.collect(ctx, tq, cfg)
		if err != nil {
			lastErr = err
			continue
		}
		pics = append(pics, got...)
	}
	if len(pics) == 0 {
		return nil, lastErr
	}
	return pics, nil
}

// Collect 返回最多 q.Count 张图片，调用方负责删除每张图片的临时文件。
//
// 找到至少一张时不返回错误，因此结果可能少于请求的张数。选中的作品会为 cfg.Session 占用，
// 调用方须逐张调用 Finish。错误文字可以直接展示给用户。
func (s *Service) Collect(ctx context.Context, q model.Query, cfg Options) ([]download.Picture, error) {
	ctx, cancel := collectionContext(ctx, cfg.Timeout, min(q.Count, cfg.Limit))
	defer cancel()
	return s.collect(ctx, q, cfg)
}

func (s *Service) collect(ctx context.Context, q model.Query, cfg Options) ([]download.Picture, error) {
	start := time.Now()
	if cfg.Rejects(q) {
		slog.Info("Image query rejected by content filter", "mode", string(q.Mode))
		return nil, errNoMatch
	}
	q.Adult = cfg.Adult
	q.Quality = cfg.Quality
	q.ExcludeAI = cfg.ExcludeAI
	q.Count = min(q.Count, cfg.Limit)

	if q.Count < 1 {
		return nil, errNoMatch
	}
	// 种子、翻页与下载共用总预算。为上层发送预留时间。
	seedTraits, pages, err := s.seed(ctx, &q, cfg)
	if err != nil {
		return nil, err
	}
	var seed model.Work
	if len(pages) > 0 {
		seed = pages[0]
	}

	seen := map[model.ArtworkTarget]bool{}
	var out []download.Picture
	var failed error
	repeated := false
	filtered := 0
	allowRepeat := q.Mode == model.Artwork
	dlOpts := download.Options{
		Timeout:               cfg.Timeout,
		MaxBytes:              cfg.MaxBytes,
		AutoDowngradeOriginal: cfg.AutoDowngradeOriginal,
		Selection:             q.Selection,
	}

	tryWork := func(w model.Work, traits provider.Traits, isExtraPage bool) bool {
		if ctx.Err() != nil {
			return false
		}
		key := model.ArtworkTarget{PID: w.PID}
		if isExtraPage {
			key.Page = w.Page
		}
		if seen[key] {
			return true
		}
		if !matches(w, q, cfg) {
			filtered++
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
			s.Finish(cfg.Session, w, false)
			failed = e
		} else {
			out = append(out, pic)
			if len(out) >= q.Count {
				return false
			}
		}
		return len(seen) < maxAttempts
	}

	if len(pages) > 0 {
		for _, w := range pages[1:] {
			if !tryWork(w, seedTraits, true) {
				break
			}
		}
	}
	if len(out) < q.Count && len(seen) < maxAttempts && ctx.Err() == nil {
		src, b, err := s.selectSource(ctx, q, cfg)
		if err != nil {
			if failed == nil && (!repeated || err != errNoMatch) {
				failed = err
			}
		} else {
			traits := src.Traits()
			for w, err := range candidates(ctx, src, q, b, cfg.Timeout, seed) {
				if err != nil {
					failed = err
					break
				}
				if !tryWork(w, traits, false) {
					break
				}
			}
		}
	}

	// 一张都没有时，说明最接近的原因。
	if len(out) > 0 {
		slog.Info("Collected images for delivery",
			"mode", string(q.Mode), "requested", q.Count, "collected", len(out),
			"attempts", len(seen), "filtered", filtered, "elapsed_ms", time.Since(start).Milliseconds())
		return out, nil
	}
	slog.Warn("Image collection produced no sendable images",
		"mode", string(q.Mode), "requested", q.Count, "attempts", len(seen),
		"filtered", filtered, "repeated", repeated, "ctx_err", ctx.Err() != nil,
		"failed", failed, "elapsed_ms", time.Since(start).Milliseconds())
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

// collectionContext 为收集过程设置总时限，同时为上传与平台发图预留足够时间。
func collectionContext(ctx context.Context, timeout time.Duration, count int) (context.Context, context.CancelFunc) {
	budget := timeout * time.Duration(max(3, count))
	if d, ok := ctx.Deadline(); ok {
		left := time.Until(d)
		reserve := min(10*time.Second, max(3*time.Second, left/3))
		if left <= reserve {
			reserve = left / 2
		}
		budget = min(budget, max(left-reserve, time.Second))
	}
	return context.WithTimeout(ctx, budget)
}
