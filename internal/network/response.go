package network

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
)

var errResponse = errors.New("无效的 HTTP 响应")

// JSON 把成功的响应解析到 dst 并关闭响应。响应最大 8 MiB。
// 错误与日志都不包含上游响应体或凭据。
func JSON(resp *http.Response, dst any) error {
	defer resp.Body.Close()
	host, path := "", ""
	if resp.Request != nil && resp.Request.URL != nil {
		host = resp.Request.URL.Host
		path = resp.Request.URL.Path
	}
	if resp.StatusCode != http.StatusOK {
		slog.Warn("Upstream returned non-200 status",
			"host", host, "path", path, "status", resp.StatusCode,
			"content_type", resp.Header.Get("Content-Type"))
		return errResponse
	}
	const limit = 8 << 20
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		slog.Warn("Failed to read upstream JSON body",
			"host", host, "path", path, "reason", SafeError(err))
		return errResponse
	}
	if len(b) > limit {
		slog.Warn("Upstream JSON response exceeded limit",
			"host", host, "path", path, "limit_bytes", limit)
		return errResponse
	}
	if err := json.Unmarshal(b, dst); err != nil {
		slog.Warn("Failed to decode upstream JSON response",
			"host", host, "path", path, "content_type", resp.Header.Get("Content-Type"), "body_bytes", len(b))
		return errResponse
	}
	return nil
}
