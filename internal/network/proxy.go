package network

import (
	"errors"
	"net/url"
	"strconv"
	"strings"
)

// ProxyURL 校验出站代理地址，raw 为空时返回 nil，表示直连。
// 支持 http、socks5 和 socks5h，必须包含端口。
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
