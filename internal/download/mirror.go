package download

import (
	"errors"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/provider"
)

// Origins 校验并去重管理员填写的反代源地址，最多五个，不能包含账号、路径或参数。
func Origins(values []string) ([]url.URL, error) {
	var list []url.URL
	seen := map[string]bool{}
	for _, raw := range values {
		u, err := url.Parse(strings.TrimSpace(raw))
		if err != nil || u.Hostname() == "" || u.User != nil || u.Path != "" && u.Path != "/" || strings.ContainsAny(raw, "?#") || u.Scheme != "https" && u.Scheme != "http" {
			return nil, errors.New("请填写有效的图片反代源地址")
		}
		if port := u.Port(); port != "" {
			n, e := strconv.Atoi(port)
			if e != nil || n < 1 || n > 65535 {
				return nil, errors.New("图片反代端口无效")
			}
		}
		u.Host = strings.ToLower(u.Host)
		u.Path = ""
		if !seen[u.String()] {
			list = append(list, *u)
			seen[u.String()] = true
		}
	}
	if len(list) > 5 {
		return nil, errors.New("图片反代最多五个地址")
	}
	return list, nil
}

// addresses 返回下载 raw 时依次尝试的地址。主机不在图源的允许列表中时返回空。
func addresses(raw string, from provider.Traits, mirrors []url.URL) []string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return nil
	}
	host := strings.ToLower(u.Host)
	if !slices.Contains(from.ImageHosts, host) {
		return nil
	}
	var out []string
	if from.Mirrored {
		for _, m := range mirrors {
			clone := *u
			clone.Host = m.Host
			clone.Scheme = m.Scheme
			if clone.String() != raw {
				out = append(out, clone.String())
			}
		}
	}
	return append(out, raw)
}
