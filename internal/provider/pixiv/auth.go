package pixiv

import (
	"context"
	"crypto/md5"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/network"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/provider"
)

// token 返回访问令牌，没有可用令牌时用刷新令牌换取。rejected 是刚被接口拒绝的令牌，不会再次返回。
//
// 移动端认证参数与 PixivPy 一致，只有刷新令牌来自用户配置。不要把表单或请求头写入日志。
func (c *Client) token(ctx context.Context, rejected string) (string, error) {
	for {
		c.mu.Lock()
		if c.access != "" && c.access != rejected && time.Now().Before(c.expiry) {
			access := c.access
			c.mu.Unlock()
			return access, nil
		}
		if done := c.refreshing; done != nil {
			c.mu.Unlock()
			select {
			case <-ctx.Done():
				return "", provider.ErrAPI
			case <-done:
				continue
			}
		}
		c.refreshing = make(chan struct{})
		c.mu.Unlock()
		defer func() {
			c.mu.Lock()
			close(c.refreshing)
			c.refreshing = nil
			c.mu.Unlock()
		}()
		return c.refresh(ctx)
	}
}

func (c *Client) refresh(ctx context.Context) (string, error) {
	if c.Refresh == "" {
		return "", provider.ErrAuth
	}
	form := url.Values{"grant_type": {"refresh_token"}, "refresh_token": {c.Refresh}, "get_secure_url": {"1"},
		"client_id": {"MOBrBDS8blbauoSck0ZfDbtuzpyT"}, "client_secret": {"lsACyCD94FhDUtGTXi3QzcFE2uU1hqtDaKeqrdwj"}}
	req, err := http.NewRequestWithContext(ctx, "POST", "https://oauth.secure.pixiv.net/auth/token", strings.NewReader(form.Encode()))
	if err != nil {
		return "", provider.ErrAuth
	}
	stamp := time.Now().UTC().Format("2006-01-02T15:04:05+00:00")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", agent)
	req.Header.Set("X-Client-Time", stamp)
	req.Header.Set("X-Client-Hash", fmt.Sprintf("%x", md5.Sum([]byte(stamp+"28c1fdd170a5204386cb1313c7077b34f83e4aaf4aa829ce78c231e05b0bae2c"))))
	resp, err := c.HTTP.Do(req)
	if err != nil {
		slog.Warn("Pixiv OAuth token refresh request failed", "reason", network.SafeError(err))
		return "", provider.ErrAPI
	}
	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		status := resp.StatusCode
		resp.Body.Close()
		slog.Warn("Pixiv OAuth token refresh unavailable", "status", status)
		return "", provider.ErrAPI
	}
	type credentials struct {
		Access  string `json:"access_token"`
		Seconds int    `json:"expires_in"`
	}
	var result struct {
		credentials
		Response credentials
	}
	if network.JSON(resp, &result) != nil {
		slog.Warn("Pixiv OAuth token refresh rejected or unreadable")
		return "", provider.ErrAuth
	}
	v := result.credentials
	if v.Access == "" {
		v = result.Response
	}
	if v.Access == "" || v.Seconds <= 0 {
		slog.Warn("Pixiv OAuth token refresh returned invalid credentials payload")
		return "", provider.ErrAuth
	}
	// 提前更新，避免请求途中过期。
	c.mu.Lock()
	defer c.mu.Unlock()
	c.access = v.Access
	c.expiry = time.Now().Add(time.Duration(v.Seconds-min(600, v.Seconds/5)) * time.Second)
	slog.Info("Refreshed Pixiv access token", "expires_in_sec", v.Seconds)
	return c.access, nil
}
