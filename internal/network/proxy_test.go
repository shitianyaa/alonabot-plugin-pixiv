package network

import (
	"net/http"
	"testing"
)

func TestProxy(t *testing.T) {
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:1")
	for _, raw := range []string{"", "http://localhost:80", "socks5://localhost:1080", "socks5h://localhost:1080"} {
		u, err := ProxyURL(raw)
		if err != nil {
			t.Fatal(err)
		}
		c := Client(u)
		req, _ := http.NewRequest("GET", "https://i.pximg.net/test", nil)
		got, err := c.Transport.(*http.Transport).Proxy(req)
		if err != nil || got != u {
			t.Fatal("proxy inherited or lost")
		}
	}
	for _, raw := range []string{"http://host", "https://host:443", "http://host:1/bad", "http://host:0"} {
		if _, err := ProxyURL(raw); err == nil {
			t.Error(raw)
		}
	}
}
