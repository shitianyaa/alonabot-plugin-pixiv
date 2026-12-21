package network

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

var errResponse = errors.New("无效的 HTTP 响应")

// Decode only bounded JSON, without exposing upstream errors or credentials.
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
