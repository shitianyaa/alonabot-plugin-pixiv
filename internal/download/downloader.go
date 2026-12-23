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

type Downloader struct {
	HTTP    *http.Client
	Mirrors []url.URL
}

type Picture struct {
	Work       model.Work
	Source     provider.ID
	Path, MIME string
}

func (p Picture) Remove() { _ = os.Remove(p.Path) }

var ErrTooLarge = errors.New("图片超过大小上限")
var badImage = errors.New("图片下载失败或格式不支持")

func (s *Downloader) Download(ctx context.Context, w model.Work, id provider.ID, timeout time.Duration, maxBytes int64) (Picture, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	for _, address := range addresses(w.URL, id, s.Mirrors) {
		pic, err := s.tryImage(ctx, address, w, maxBytes)
		pic.Source = id
		if err == nil || errors.Is(err, ErrTooLarge) || ctx.Err() != nil {
			return pic, err
		}
	}
	return Picture{}, badImage
}

func (s *Downloader) tryImage(ctx context.Context, address string, w model.Work, limit int64) (Picture, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", address, nil)
	if err != nil {
		return Picture{}, badImage
	}
	req.Header.Set("Referer", "https://www.pixiv.net/")
	resp, err := s.HTTP.Do(req)
	if err != nil {
		return Picture{}, badImage
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return Picture{}, badImage
	}
	if limit == 0 {
		limit = 128 << 20
	} // Hard safety bound when the configurable limit is off.
	if resp.ContentLength > limit {
		return Picture{}, ErrTooLarge
	}
	var prefix [512]byte
	n, err := io.ReadFull(resp.Body, prefix[:])
	if err != nil && err != io.ErrUnexpectedEOF {
		return Picture{}, badImage
	}
	if int64(n) > limit {
		return Picture{}, ErrTooLarge
	}
	mime := http.DetectContentType(prefix[:n])
	switch mime {
	case "image/jpeg", "image/png", "image/gif", "image/webp":
	default:
		return Picture{}, badImage
	}
	f, err := os.CreateTemp("", "pixiv-*")
	if err != nil {
		return Picture{}, badImage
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
		return Picture{}, badImage
	}
	return pic, nil
}
