package pixiv

import (
	"context"
	"crypto/md5"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/network"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/provider"
)

// The mobile OAuth protocol parameters match PixivPy. Only the user's
// refresh token is supplied by configuration. Never log the form or headers.
func (c *Client) token(ctx context.Context, rejected string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.access != "" && c.access != rejected && time.Now().Before(c.expiry) {
		return c.access, nil
	}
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
		return "", provider.ErrAuth
	}
	v := result.credentials
	if v.Access == "" {
		v = result.Response
	}
	if v.Access == "" || v.Seconds <= 0 {
		return "", provider.ErrAuth
	}
	c.access = v.Access
	c.expiry = time.Now().Add(time.Duration(v.Seconds-min(600, v.Seconds/5)) * time.Second)
	return c.access, nil
}
