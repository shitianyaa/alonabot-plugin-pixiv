package service

import (
	"context"
	"errors"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/model"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/provider"
)

// SearchUsers 使用支持画师查询的图源搜索公开画师，并按内容规则过滤结果。
func (s *Service) SearchUsers(ctx context.Context, word, cursor string, cfg Options) ([]model.User, string, error) {
	searcher, ok := pickCapability[provider.UserSearcher](s.Sources, cfg.Preferred)
	if !ok {
		return nil, "", provider.ErrAuthRequired
	}
	ctx, cancel := context.WithTimeout(ctx, cfg.Timeout)
	defer cancel()
	users, next, err := searcher.SearchUsers(ctx, word, cursor)
	if err != nil {
		return nil, "", err
	}
	filtered := make([]model.User, 0, len(users))
	for _, u := range users {
		if cfg.AllowsUser(u) {
			filtered = append(filtered, u)
		}
	}
	return filtered, next, nil
}

// GetUser 查询指定画师的公开身份，并按内容规则过滤结果。
func (s *Service) GetUser(ctx context.Context, userID string, cfg Options) (model.User, error) {
	searcher, ok := pickCapability[provider.UserSearcher](s.Sources, cfg.Preferred)
	if !ok {
		return model.User{}, provider.ErrAuthRequired
	}
	ctx, cancel := context.WithTimeout(ctx, cfg.Timeout)
	defer cancel()
	user, err := searcher.GetUser(ctx, userID)
	if err != nil {
		return model.User{}, err
	}
	if !cfg.AllowsUser(user) {
		return model.User{}, errors.New("该画师信息不符合当前内容安全要求。")
	}
	return user, nil
}

// StatsFetcher 为整批作品选择同一个热度图源，优先使用 preferred。
func (s *Service) StatsFetcher(preferred provider.ID) (provider.StatsFetcher, bool) {
	return pickCapability[provider.StatsFetcher](s.Sources, preferred)
}

func pickCapability[T any](sources []provider.Provider, preferred provider.ID) (T, bool) {
	var fallback T
	hasFallback := false
	for _, src := range sources {
		cap, ok := src.(T)
		if !ok {
			continue
		}
		if src.Traits().ID == preferred {
			return cap, true
		}
		if !hasFallback {
			fallback = cap
			hasFallback = true
		}
	}
	return fallback, hasFallback
}
