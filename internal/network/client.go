// Package network 创建访问上游的 HTTP 客户端，并校验代理地址和响应。
package network

import (
	"net/http"
	"net/url"
	"time"
)

// Client 创建只使用 proxy 的 HTTP 客户端，proxy 为空时直连。
//
// 不读取环境变量中的代理，也不跟随重定向，避免请求落到预期之外的主机。
func Client(proxy *url.URL) *http.Client {
	transport := &http.Transport{
		Proxy:               http.ProxyURL(proxy),
		IdleConnTimeout:     60 * time.Second,
		TLSHandshakeTimeout: 10 * time.Second,
		MaxIdleConnsPerHost: 4,
	}
	return &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}
