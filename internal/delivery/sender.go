// Package delivery 上传图片并发到当前会话，返回平台确认送达的作品。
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

// Conversation 是接收图片的会话。
type Conversation interface {
	context.Context
	Session() string
	Send(message.Content, ...send.Options) (*message.SendResult, error)
	MessageFormats(string) (*message.OutboundDescription, error)
}

// upload 把临时文件交给 Core 的媒体库，返回可以发送的图片。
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

// Options 是会话的发送设置。
type Options struct {
	MaxCount         int    // 单次张数上限，请求超过时在消息中说明。
	ForwardThreshold int    // 图片数量大于此值时合并转发（SendMode 为 auto 或空时生效）。
	SendMode         string // auto/空串按阈值，single 强制逐张直发，forward 在会话支持时强制合并转发。
	ShowInfo         bool   // 显示标题和 PID。
}

// Send 发送图片，返回平台确认送达的作品。requested 是用户请求的张数，用来说明为什么变少。
//
// 合并转发是一条消息，其中的作品要么全部确认，要么全部不确认。发送状态不明时停止后续发送，
// 不重发也不返回错误。返回错误表示没有发出任何图片，文字可以直接展示给用户。
func Send(c Conversation, pics []download.Picture, requested int, opts Options) ([]model.Work, error) {
	// 1. 确认会话支持的消息格式。
	forward := true
	if desc, err := c.MessageFormats(c.Session()); err == nil && desc != nil {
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
	// 2. 上传图片，跳过失败的。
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
	// 3. 张数变少时，在最后一张后面说明原因。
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
	// 4. 合并转发或逐张发送。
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
	useForward := forward && len(items) > opts.ForwardThreshold
	switch opts.SendMode {
	case "single":
		useForward = false
	case "forward":
		useForward = forward
	}
	if useForward {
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
