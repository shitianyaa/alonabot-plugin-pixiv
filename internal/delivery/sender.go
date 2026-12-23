package delivery

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/AlonaBot/AlonaBot/sdk/media"
	"github.com/AlonaBot/AlonaBot/sdk/message"
	"github.com/AlonaBot/AlonaBot/sdk/send"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/download"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/model"
)

// Conversation is the chat that receives the images.
type Conversation interface {
	context.Context
	Session() string
	Send(message.Content, ...send.Options) (*message.SendResult, error)
	GetMessageFormats(string) (*message.OutboundDescription, error)
}

func upload(c Conversation, pic download.Picture) (message.ImageSegment, error) {
	f, err := os.Open(pic.Path)
	if err != nil {
		return message.ImageSegment{}, err
	}
	defer f.Close()
	ref, err := media.Upload(c, f, pic.MIME)
	if err != nil {
		return message.ImageSegment{}, err
	}
	return message.Image(ref.Source()), nil
}

type Options struct {
	MaxCount         int
	ForwardThreshold int
	ShowInfo         bool
}

// Send returns the works whose delivery the platform confirmed. A forwarded
// bundle is a single message, so its works are confirmed together or not at all.
func Send(c Conversation, pics []download.Picture, requested int, opts Options) ([]model.Work, error) {
	forward := true
	if desc, err := c.GetMessageFormats(c.Session()); err == nil && desc != nil {
		for _, f := range desc.Formats {
			if f.Status != message.SupportUnsupported {
				continue
			}
			switch f.Name {
			case "forward":
				forward = false
			case "image":
				return nil, errors.New("此会话不支持图片。")
			}
		}
	}
	var items []message.ForwardItem
	var works []model.Work
	for _, pic := range pics {
		img, err := upload(c, pic)
		if err != nil {
			slog.Warn("Could not upload an image", "pid", pic.Work.PID, "error", err)
			continue
		}
		chain := artworkChain(pic.Work, img, opts.ShowInfo)
		items = append(items, message.ForwardItem{Chain: chain})
		works = append(works, pic.Work)
	}
	if len(items) == 0 {
		return nil, errors.New("媒体上传失败，请检查容量和媒体配置。")
	}
	limit := min(requested, opts.MaxCount)
	var notes []string
	if limit < requested {
		notes = append(notes, fmt.Sprintf("本次上限 %d 张", limit))
	}
	if len(items) < limit {
		notes = append(notes, fmt.Sprintf("仅有 %d 张可发送", len(items)))
	}
	if len(notes) > 0 {
		last := &items[len(items)-1]
		last.Chain = append(last.Chain, message.Text("\n"+strings.Join(notes, "，")))
	}
	send := func(content message.Content) bool {
		res, err := c.Send(content)
		var status message.SendStatus
		if res != nil {
			status = res.Status
		}
		if err != nil || status != message.SendAccepted {
			slog.Warn("A send was not fully confirmed, the remaining images are skipped", "status", int(status), "error", err)
			return false
		}
		return true
	}
	if forward && len(items) > opts.ForwardThreshold {
		if !send(message.Forward(items...)) {
			return nil, nil
		}
		return works, nil
	}
	for i, item := range items {
		if !send(item.Chain) {
			return works[:i], nil
		}
	}
	return works, nil
}
