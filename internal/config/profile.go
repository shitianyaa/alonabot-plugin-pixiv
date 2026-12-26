package config

import (
	"maps"

	"github.com/AlonaBot/AlonaBot/sdk/config"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/service"
)

// Profile 是当前会话生效的设置。
type Profile struct {
	Search    service.Options
	Threshold int // 图片数量大于此值时合并转发。
}

// Resolve 把会话设置叠加到全局规则上，会话只能追加屏蔽内容，不能移除全局规则。
func (g Global) Resolve(v config.Config) (Profile, error) {
	p := Profile{Search: g.defaults, Threshold: int(v.Int("forward_threshold"))}
	p.Search.Adult = v.Bool("allow_r18")
	p.Search.ExcludeAI = v.Bool("exclude_ai")
	p.Search.ExcludeManga = v.Bool("filter_manga")
	p.Search.Quality = v.String("image_quality")
	p.Search.AutoDowngradeOriginal = v.Bool("auto_downgrade_original")
	p.Search.Limit = int(v.Int("max_count"))
	if p.Search.Limit < 1 || p.Search.Limit > 20 || p.Threshold < 0 || p.Threshold > 20 {
		return Profile{}, errInvalid
	}
	if extra := v.Strings("custom_terms"); len(extra) > 0 {
		p.Search.Terms = maps.Clone(g.defaults.Terms)
		if err := addTerms(p.Search.Terms, extra); err != nil {
			return Profile{}, err
		}
	}
	if extra := v.Strings("custom_blacklisted_illust_ids"); len(extra) > 0 {
		p.Search.Blocked = maps.Clone(g.defaults.Blocked)
		if err := addIDs(p.Search.Blocked, extra); err != nil {
			return Profile{}, err
		}
	}
	return p, nil
}
