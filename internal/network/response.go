package network

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

var errResponse = errors.New("无效的 HTTP 响应")

// JSON 把成功的响应解析到 dst 并关闭响应。响应最大 8 MiB。
// 错误不包含上游内容，避免泄露凭据。
func JSON(resp *http.Response, dst any) error {
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return errResponse
	}
	const limit = 8 << 20
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || len(b) > limit || json.Unmarshal(b, dst) != nil {
		return errResponse
	}
	return nil
}
