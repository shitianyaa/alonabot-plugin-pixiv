package network

import (
	"net/http"
	"net/url"
	"time"
)

func Client(proxy *url.URL) *http.Client {
	transport := &http.Transport{
		Proxy:               http.ProxyURL(proxy),
		IdleConnTimeout:     60 * time.Second,
		TLSHandshakeTimeout: 10 * time.Second,
		MaxIdleConnsPerHost: 4,
	}
	return &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}
