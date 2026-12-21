package network

import (
	"errors"
	"net/url"
	"strconv"
	"strings"
)

func ProxyURL(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	bad := errors.New("出站代理地址无效")
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.Path != "" && u.Path != "/" || strings.ContainsAny(raw, "?#") {
		return nil, bad
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil || port < 1 || port > 65535 {
		return nil, bad
	}
	switch u.Scheme {
	case "http", "socks5", "socks5h":
	default:
		return nil, bad
	}
	return u, nil
}
