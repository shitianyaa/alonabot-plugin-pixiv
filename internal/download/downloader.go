// Package download 下载图片到临时文件，校验来源主机、大小、格式与可选尺寸。
package download

import (
	"context"
	"encoding/binary"
	"errors"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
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

// Options 描述单次下载的超时、大小限制与可选行为。
type Options struct {
	Timeout               time.Duration
	MaxBytes              int64 // 0 表示只使用下载器的保护上限。
	AutoDowngradeOriginal bool  // 原图超限时允许使用 Work.FallbackURL 重试一次。
	Selection             model.Selection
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

// ErrDimensionMismatch 表示实际图片尺寸不符合筛选条件。
var ErrDimensionMismatch = errors.New("图片尺寸不符合筛选条件")

var errBadImage = errors.New("图片下载失败或格式不支持")

// Download 依次尝试反代和原地址，返回第一张有效图片，调用方负责删除。
//
// from 是作品来自的图源，决定可用的主机和反代。opts.Timeout 由全部尝试共用。
// opts.MaxBytes 为 0 时只受 128 MiB 的保护上限约束。原图超限且允许自动降档时会改试 FallbackURL 一次。
func (s *Downloader) Download(ctx context.Context, w model.Work, from provider.Traits, opts Options) (Picture, error) {
	ctx, cancel := context.WithTimeout(ctx, opts.Timeout)
	defer cancel()
	pic, err := s.downloadURL(ctx, w, w.URL, from, opts)
	if errors.Is(err, ErrTooLarge) && opts.AutoDowngradeOriginal && w.FallbackURL != "" && w.FallbackURL != w.URL && ctx.Err() == nil {
		downgraded := w
		downgraded.URL = w.FallbackURL
		return s.downloadURL(ctx, downgraded, w.FallbackURL, from, opts)
	}
	return pic, err
}

func (s *Downloader) downloadURL(ctx context.Context, w model.Work, rawURL string, from provider.Traits, opts Options) (Picture, error) {
	for _, address := range addresses(rawURL, from, s.Mirrors) {
		pic, err := s.tryImage(ctx, address, from.Referer, w, opts.MaxBytes, opts.Selection)
		pic.Source = from.ID
		if err == nil || errors.Is(err, ErrTooLarge) || errors.Is(err, ErrDimensionMismatch) || ctx.Err() != nil {
			return pic, err
		}
	}
	return Picture{}, errBadImage
}

// hardLimit 是关闭大小上限后仍然生效的保护上限。
const hardLimit = 128 << 20

// tryImage 从一个地址下载图片。先检查开头的格式再写文件，失败时不留下临时文件。
func (s *Downloader) tryImage(ctx context.Context, address, referer string, w model.Work, limit int64, sel model.Selection) (Picture, error) {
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
	if sel.Active() {
		width, height, ok := readImageSize(pic.Path, mime)
		if !ok || !sel.Matches(width, height) {
			pic.Remove()
			return Picture{}, ErrDimensionMismatch
		}
		pic.Work.Width, pic.Work.Height = width, height
	}
	return pic, nil
}

func readImageSize(path, mime string) (int, int, bool) {
	f, err := os.Open(path)
	if err != nil {
		return 0, 0, false
	}
	defer f.Close()
	if mime == "image/webp" {
		return decodeWebPSize(f)
	}
	cfg, _, err := image.DecodeConfig(f)
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return 0, 0, false
	}
	return cfg.Width, cfg.Height, true
}

func decodeWebPSize(r io.Reader) (int, int, bool) {
	var header [12]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return 0, 0, false
	}
	if string(header[0:4]) != "RIFF" || string(header[8:12]) != "WEBP" {
		return 0, 0, false
	}
	var chunkHeader [8]byte
	if _, err := io.ReadFull(r, chunkHeader[:]); err != nil {
		return 0, 0, false
	}
	fourCC := string(chunkHeader[0:4])
	size := binary.LittleEndian.Uint32(chunkHeader[4:8])
	switch fourCC {
	case "VP8X":
		if size < 10 {
			return 0, 0, false
		}
		var b [10]byte
		if _, err := io.ReadFull(r, b[:]); err != nil {
			return 0, 0, false
		}
		w := 1 + int(b[4]) | int(b[5])<<8 | int(b[6])<<16
		h := 1 + int(b[7]) | int(b[8])<<8 | int(b[9])<<16
		return w, h, w > 0 && h > 0
	case "VP8L":
		if size < 5 {
			return 0, 0, false
		}
		var b [5]byte
		if _, err := io.ReadFull(r, b[:]); err != nil || b[0] != 0x2f {
			return 0, 0, false
		}
		w := 1 + (int(b[2]&0x3f)<<8 | int(b[1]))
		h := 1 + (int(b[4]&0x0f)<<10 | int(b[3])<<2 | int(b[2])>>6)
		return w, h, w > 0 && h > 0
	case "VP8 ":
		if size < 10 {
			return 0, 0, false
		}
		var b [10]byte
		if _, err := io.ReadFull(r, b[:]); err != nil {
			return 0, 0, false
		}
		if b[3] != 0x9d || b[4] != 0x01 || b[5] != 0x2a {
			return 0, 0, false
		}
		w := int(binary.LittleEndian.Uint16(b[6:8]) & 0x3fff)
		h := int(binary.LittleEndian.Uint16(b[8:10]) & 0x3fff)
		return w, h, w > 0 && h > 0
	default:
		return 0, 0, false
	}
}
