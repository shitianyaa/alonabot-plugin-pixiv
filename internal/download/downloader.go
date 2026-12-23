// Package download 下载图片到临时文件，校验来源主机、大小和格式。
package download

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"time"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/model"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/provider"
)

// Downloader 下载作品图片，可以并发使用。
type Downloader struct {
	HTTP    *http.Client
	Mirrors []url.URL // 反代源地址，由 Origins 校验。按顺序尝试，最后使用原地址。
}

// Picture 是下载到临时文件的一张作品，使用后须调用 Remove。
type Picture struct {
	Work       model.Work
	Source     provider.ID
	Path, MIME string
}

// Remove 删除临时文件，可以重复调用。
func (p Picture) Remove() { _ = os.Remove(p.Path) }

// ErrTooLarge 表示图片超过大小上限，文字可以直接展示给用户。
var ErrTooLarge = errors.New("图片超过大小上限")
var errBadImage = errors.New("图片下载失败或格式不支持")

// Download 依次尝试反代和原地址，返回第一张有效图片，调用方负责删除。
//
// from 是作品来自的图源，决定可用的主机和反代。timeout 由全部尝试共用。
// maxBytes 为 0 时只受 128 MiB 的保护上限约束。图片超过上限时不再尝试其他地址。
func (s *Downloader) Download(ctx context.Context, w model.Work, from provider.Traits, timeout time.Duration, maxBytes int64) (Picture, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	for _, address := range addresses(w.URL, from, s.Mirrors) {
		pic, err := s.tryImage(ctx, address, from.Referer, w, maxBytes)
		pic.Source = from.ID
		if err == nil || errors.Is(err, ErrTooLarge) || ctx.Err() != nil {
			return pic, err
		}
	}
	return Picture{}, errBadImage
}

// hardLimit 是关闭大小上限后仍然生效的保护上限。
const hardLimit = 128 << 20

// tryImage 从一个地址下载图片。先检查开头的格式再写文件，失败时不留下临时文件。
func (s *Downloader) tryImage(ctx context.Context, address, referer string, w model.Work, limit int64) (Picture, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", address, nil)
	if err != nil {
		return Picture{}, errBadImage
	}
	req.Header.Set("Referer", referer)
	resp, err := s.HTTP.Do(req)
	if err != nil {
		return Picture{}, errBadImage
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return Picture{}, errBadImage
	}
	if limit == 0 {
		limit = hardLimit
	}
	if resp.ContentLength > limit {
		return Picture{}, ErrTooLarge
	}
	var prefix [512]byte
	n, err := io.ReadFull(resp.Body, prefix[:])
	if err != nil && err != io.ErrUnexpectedEOF {
		return Picture{}, errBadImage
	}
	if int64(n) > limit {
		return Picture{}, ErrTooLarge
	}
	mime := http.DetectContentType(prefix[:n])
	switch mime {
	case "image/jpeg", "image/png", "image/gif", "image/webp":
	default:
		return Picture{}, errBadImage
	}
	f, err := os.CreateTemp("", "pixiv-*")
	if err != nil {
		return Picture{}, errBadImage
	}
	pic := Picture{Work: w, Path: f.Name(), MIME: mime}
	_, err = f.Write(prefix[:n])
	var size int64
	if err == nil {
		size, err = io.Copy(f, io.LimitReader(resp.Body, limit-int64(n)+1))
	}
	closeErr := f.Close()
	if size+int64(n) > limit {
		pic.Remove()
		return Picture{}, ErrTooLarge
	}
	if err != nil || closeErr != nil {
		pic.Remove()
		return Picture{}, errBadImage
	}
	return pic, nil
}
