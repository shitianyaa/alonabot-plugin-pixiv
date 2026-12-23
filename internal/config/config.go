package config

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/AlonaBot/AlonaBot/sdk/config"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/filter"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/service"
)

var errInvalid = errors.New("配置无效，请管理员检查画境拾珍配置。")

// maxPrice keeps price times count far away from int64 overflow.
const maxPrice = 1_000_000_000

type Global struct {
	defaults service.Options
	Cooldown time.Duration
	ShowInfo bool
	Price    int64 // Per confirmed image. 0 makes images free.
}

type Connection struct {
	Proxy            string
	Mirrors          []string
	DirectLoliconAPI bool
	PixivToken       string
}

func ReadConnection(v config.Config) Connection {
	return Connection{
		Proxy:            v.String("network_proxy_url"),
		Mirrors:          v.Strings("lolicon_image_proxy_origins"),
		DirectLoliconAPI: v.String("network_proxy_mode") == "Lolicon API 不走代理",
		PixivToken:       strings.TrimSpace(v.String("pixiv_refresh_token")),
	}
}

func ReadGlobal(v config.Config) (Global, error) {
	timeout, delay, mb := v.Int("request_timeout"), v.Int("rate_limit_seconds"), v.Int("max_image_mb")
	if timeout < 5 || timeout > 120 || delay < 0 || delay > 60 || mb < 0 || mb > 25 {
		return Global{}, errInvalid
	}
	policy := filter.Policy{
		Strict:  v.String("keyword_match_mode") == "严格",
		Terms:   map[string]bool{},
		Blocked: map[string]bool{},
	}
	if err := addTerms(policy.Terms, v.Strings("global_safety_terms")); err != nil {
		return Global{}, err
	}
	if err := addIDs(policy.Blocked, v.Strings("global_blacklisted_illust_ids")); err != nil {
		return Global{}, err
	}
	price := v.Int("image_price")
	if price < 0 || price > maxPrice {
		return Global{}, errInvalid
	}
	return Global{
		defaults: service.Options{
			Policy:     policy,
			PixivFirst: v.String("preferred_image_source") == "Pixiv",
			Timeout:    time.Duration(timeout) * time.Second,
			MaxBytes:   mb << 20,
		},
		Cooldown: time.Duration(delay) * time.Second,
		ShowInfo: v.Bool("show_artwork_info"),
		Price:    price,
	}, nil
}

func addTerms(terms map[string]bool, raw []string) error {
	for _, value := range raw {
		t := filter.Fold(value)
		if t == "" || utf8.RuneCountInString(t) > 64 {
			return errInvalid
		}
		terms[t] = true
	}
	return nil
}

func addIDs(ids map[string]bool, raw []string) error {
	for _, value := range raw {
		id := strings.TrimLeft(strings.TrimSpace(value), "0")
		if id == "" || strings.Trim(id, "0123456789") != "" {
			return errInvalid
		}
		ids[id] = true
	}
	return nil
}
