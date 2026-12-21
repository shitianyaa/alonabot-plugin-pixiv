package delivery

import (
	"fmt"
	"os"
	"strings"

	"github.com/AlonaBot/AlonaBot/sdk"
	"github.com/AlonaBot/AlonaBot/sdk/media"
	"github.com/AlonaBot/AlonaBot/sdk/message"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/download"
)

func upload(c *sdk.CommandContext, pic download.Picture) (message.ImageSegment, error) {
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

func Send(c *sdk.CommandContext, pics []download.Picture, requested int, opts Options) error {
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
				return c.Reply("此会话不支持图片。")
			}
		}
	}
	var items []message.ForwardItem
	for _, pic := range pics {
		img, err := upload(c, pic)
		if err != nil {
			c.Logger().Warn("媒体上传失败", "pid", pic.Work.PID)
			continue
		}
		chain := artworkChain(pic.Work, img, opts.ShowInfo)
		items = append(items, message.ForwardItem{Chain: chain})
	}
	if len(items) == 0 {
		return c.Reply("媒体上传失败，请检查容量和媒体配置。")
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
			c.Logger().Warn("发送未完全确认，停止后续发送", "status", int(status))
			return false
		}
		return true
	}
	if forward && len(items) > opts.ForwardThreshold {
		send(message.Forward(items...))
		return nil
	}
	for _, item := range items {
		if !send(item.Chain) {
			break
		}
	}
	return nil
}
