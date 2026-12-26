// Package config 读取并校验插件配置，把会话的 Profile 叠加到全局规则上。
package config

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/AlonaBot/AlonaBot/sdk/config"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/filter"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/provider"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/service"
)

var errInvalid = errors.New("配置无效，请管理员检查画境拾珍配置。")

// maxPrice 让单价乘以张数远离整数溢出。
const maxPrice = 1_000_000_000

// Global 是所有会话共用的设置。
type Global struct {
	defaults service.Options // 只读，会话设置在副本上叠加。
	Cooldown time.Duration
	ShowInfo bool
	Price    int64 // 每张确认送达图片的价格，0 为免费。
}

// Connection 是访问上游的设置，修改后需要重载插件。
type Connection struct {
	ProxyEnabled     bool
	Proxy            string
	Mirrors          []string
	DirectLoliconAPI bool
	PixivToken       string
}

// ReadConnection 读取连接设置，地址由使用方校验。
func ReadConnection(v config.Config) Connection {
	c := Connection{
		ProxyEnabled: v.Bool("network_proxy"),
		Mirrors:      v.Strings("lolicon_image_proxy_origins"),
		PixivToken:   strings.TrimSpace(v.String("pixiv_refresh_token")),
	}
	if c.ProxyEnabled {
		c.Proxy = strings.TrimSpace(v.String("network_proxy_url"))
		c.DirectLoliconAPI = v.String("network_proxy_mode") == "Lolicon API 不走代理"
	}
	return c
}

// ReadGlobal 读取并校验全局设置，在插件启动时调用。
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
			Policy:    policy,
			Preferred: provider.ID(strings.ToLower(v.String("preferred_image_source"))),
			Timeout:   time.Duration(timeout) * time.Second,
			MaxBytes:  mb << 20,
		},
		Cooldown: time.Duration(delay) * time.Second,
		ShowInfo: v.Bool("show_artwork_info"),
		Price:    price,
	}, nil
}

// addTerms 规范化屏蔽词并加入 terms，有一项无效就返回错误。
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

// addIDs 把作品 ID 去掉前导零后加入 ids，有一项无效就返回错误。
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
