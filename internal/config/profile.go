package config

import (
	"maps"

	"github.com/AlonaBot/AlonaBot/sdk/config"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/service"
)

type Profile struct {
	Search    service.Options
	Threshold int
}

// Resolve applies the Profile fields without modifying shared defaults.
func (g Global) Resolve(v config.Config) (Profile, error) {
	p := Profile{Search: g.defaults, Threshold: int(v.Int("forward_threshold"))}
	p.Search.Adult = v.Bool("allow_r18")
	p.Search.ExcludeAI = v.Bool("exclude_ai")
	p.Search.ExcludeManga = v.Bool("filter_manga")
	p.Search.Quality = v.String("image_quality")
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
