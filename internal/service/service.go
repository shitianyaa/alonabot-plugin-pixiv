package service

import (
	"context"
	"errors"
	"maps"
	"time"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/download"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/filter"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/model"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/provider"
)

type Service struct {
	Lolicon, Pixiv provider.Provider
	Downloader     download.Downloader
}

// Options applies to one request, including its session-specific limits.
type Options struct {
	filter.Policy
	Limit      int
	Timeout    time.Duration
	PixivFirst bool
	Quality    string
	MaxBytes   int64
}

const maxAttempts = 20

// Exclude returns options that also skip the given artworks.
func (o Options) Exclude(pids []string) Options {
	o.Blocked = maps.Clone(o.Blocked)
	for _, pid := range pids {
		o.Blocked[pid] = true
	}
	return o
}

// Reload downloads a work found earlier, provided the current rules still allow it.
func (s *Service) Reload(ctx context.Context, w model.Work, source provider.ID, cfg Options) (download.Picture, error) {
	if !cfg.Allows(w) {
		return download.Picture{}, noMatch
	}
	return s.Downloader.Download(ctx, w, source, cfg.Timeout, cfg.MaxBytes)
}

// Collect returns temporary files owned by the caller. Remove each after use.
func (s *Service) Collect(ctx context.Context, q model.Query, cfg Options) ([]download.Picture, error) {
	if cfg.Rejects(q) {
		return nil, noMatch
	}
	q.Adult = cfg.Adult
	q.Quality = cfg.Quality
	q.ExcludeAI = cfg.ExcludeAI
	q.Count = min(q.Count, cfg.Limit)
	if deadline, ok := ctx.Deadline(); ok {
		var stop context.CancelFunc
		ctx, stop = context.WithDeadline(ctx, deadline.Add(-min(time.Second*3, time.Until(deadline)/5)))
		defer stop()
	}
	src, b, err := s.selectSource(ctx, q, cfg)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, cfg.Timeout*time.Duration(max(3, q.Count)))
	defer cancel()

	seen := map[string]bool{}
	var out []download.Picture
	var failed error
	for w := range candidates(ctx, src, q, b, cfg.Timeout) {
		if seen[w.PID] || !cfg.Allows(w) || q.Portrait && !w.Portrait() {
			continue
		}
		seen[w.PID] = true
		pic, e := s.Downloader.Download(ctx, w, src.id, cfg.Timeout, cfg.MaxBytes)
		if e != nil {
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
	if len(out) > 0 {
		return out, nil
	}
	if ctx.Err() != nil {
		return nil, errors.New("取图超时，请稍后再试。")
	}
	if failed != nil {
		return nil, failed
	}
	return nil, noMatch
}
