// Package delivery 上传图片并发到当前会话，返回平台确认送达的作品。
package delivery

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/AlonaBot/AlonaBot/sdk/errcode"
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
func upload(c Conversation, pic download.Picture) (message.ImageSegment, int64, error) {
	f, err := os.Open(pic.Path)
	if err != nil {
		return message.ImageSegment{}, 0, err
	}
	defer f.Close()
	var size int64
	if info, statErr := f.Stat(); statErr == nil {
		size = info.Size()
	}
	ref, err := media.Upload(c, f, pic.MIME)
	if err != nil {
		return message.ImageSegment{}, size, err
	}
	return message.Image(ref.Source()), size, nil
}

// Options 是会话的发送设置。
type Options struct {
	MaxCount         int    // 单次张数上限，请求超过时在消息中说明。
	ForwardThreshold int    // 图片数量大于此值时合并转发（SendMode 为 auto 或空时生效）。
	SendMode         string // auto/空串按阈值，single 强制逐张直发，forward 在会话支持时强制合并转发。
	ShowInfo         bool   // 显示标题和 PID。
}

// Result 只把确认送达的图片列入 Sent，状态不明的图片另记，禁止重发。
type Result struct {
	Sent      []model.Work
	Uncertain []model.Work
	Partial   bool // 平台只接受了部分消息段，例如发出了图片但没有发出说明。
}

// Send 按平台回执逐条确认。明确拒绝、状态不明或部分成功时停止后续发送。
func Send(c Conversation, pics []download.Picture, requested int, opts Options) (Result, error) {
	var result Result
	if len(pics) == 0 {
		return result, errors.New("没有可发送的图片。")
	}
	// 1. 确认会话支持的消息格式。
	forward := true
	if desc, err := c.MessageFormats(c.Session()); err != nil {
		slog.Warn("Could not query session message formats",
			"session", c.Session(), "code", errcode.Of(err).String(), "error", err)
	} else if desc != nil {
		for _, f := range desc.Formats {
			switch f.Name {
			case "forward":
				forward = f.Status != message.SupportUnsupported
			case "image":
				if f.Status == message.SupportUnsupported || len(f.Sources) > 0 && !slices.Contains(f.Sources, message.SourceMediaRef) {
					slog.Warn("Session does not support media_ref image delivery",
						"session", c.Session(), "status", string(f.Status), "sources", f.Sources)
					return result, errors.New("此会话不支持图片。")
				}
			}
		}
	}
	// 2. 上传图片，跳过失败的；上下文已结束时提前停止。
	var items []message.ForwardItem
	var works []model.Work
	for _, pic := range pics {
		if c.Err() != nil {
			slog.Warn("Stopped uploading images because context ended",
				"session", c.Session(), "uploaded", len(items), "total", len(pics), "error", c.Err())
			break
		}
		img, size, err := upload(c, pic)
		if err != nil {
			slog.Warn("Could not upload an image to Core media store",
				"session", c.Session(), "pid", pic.Work.PID, "page", pic.Work.Page,
				"mime", pic.MIME, "bytes", size, "code", errcode.Of(err).String(), "error", err)
			continue
		}
		chain := artworkChain(pic.Work, img, opts.ShowInfo)
		items = append(items, message.ForwardItem{Chain: chain})
		works = append(works, pic.Work)
	}
	if len(items) == 0 {
		if c.Err() != nil {
			return result, errors.New("图片上传超时，请稍后再试。")
		}
		return result, errors.New("媒体上传失败，请检查容量和媒体配置。")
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
	return sendItems(c, items, works, forward, opts)
}

func sendItems(c Conversation, items []message.ForwardItem, works []model.Work, forward bool, opts Options) (Result, error) {
	merged := forward && (opts.SendMode == "forward" || opts.SendMode != "single" && len(items) > opts.ForwardThreshold)
	result, status, lastErr := deliverItems(c, items, works, merged)
	// 自动模式下合并转发被平台明确拒绝（确认未送达）时，回退逐张直发以提高多图送达率。
	if merged && status == message.SendRejected && opts.SendMode != "forward" && len(items) > 1 && len(result.Sent) == 0 && len(result.Uncertain) == 0 && c.Err() == nil {
		slog.Warn("Forward delivery rejected by platform, falling back to single-image sends",
			"session", c.Session(), "count", len(items), "code", errcode.Of(lastErr).String(), "error", lastErr)
		result, _, lastErr = deliverItems(c, items, works, false)
	}
	if len(result.Sent) == 0 && len(result.Uncertain) == 0 {
		return result, rejectedMessage(lastErr)
	}
	return result, nil
}

func deliverItems(c Conversation, items []message.ForwardItem, works []model.Work, merged bool) (Result, message.SendStatus, error) {
	var result Result
	var lastStatus message.SendStatus
	var lastErr error
	for i, item := range items {
		start := time.Now()
		var content message.Content = item.Chain
		batch := works[i : i+1]
		if merged {
			content = message.Forward(items...)
			batch = works
		}
		res, err := c.Send(content)
		if err == nil && res != nil && res.Status == message.SendAccepted {
			result.Sent = append(result.Sent, batch...)
			slog.Info("Delivered image message",
				"session", c.Session(), "merged", merged, "count", len(batch),
				"pids", workPIDs(batch), "elapsed_ms", time.Since(start).Milliseconds())
			if merged {
				break
			}
			continue
		}
		status := classifyFailureStatus(res, err)
		lastStatus, lastErr = status, err
		slog.Warn("Image delivery stopped",
			"session", c.Session(), "merged", merged, "count", len(batch),
			"pids", workPIDs(batch), "status", statusName(status),
			"code", errcode.Of(err).String(), "error", err,
			"parts", formatPartResults(res), "elapsed_ms", time.Since(start).Milliseconds())
		result.Partial = status == message.SendPartial
		if result.Partial && !merged && res != nil {
			// 直发的第 0 段固定是图片。部分平台将后续文字单独发送。
			for _, part := range res.PartResults {
				if !slices.Contains(part.SegmentIndexes, 0) {
					continue
				}
				switch part.Status {
				case message.PartAccepted:
					status = message.SendAccepted
				case message.PartRejected, message.PartNotAttempted:
					status = message.SendRejected
				}
				break
			}
		} else if status == message.SendAccepted {
			status = message.SendUnknown
		}
		lastStatus = status
		switch status {
		case message.SendAccepted:
			result.Sent = append(result.Sent, batch...)
		case message.SendRejected:
		default:
			result.Uncertain = append(result.Uncertain, batch...)
		}
		break
	}
	return result, lastStatus, lastErr
}

// classifyFailureStatus 在没有平台回执时，仅把明确不会送达的协议错误归为拒绝，其余按状态不明处理。
func classifyFailureStatus(res *message.SendResult, err error) message.SendStatus {
	if res != nil {
		return res.Status
	}
	switch errcode.Of(err) {
	case errcode.InvalidArgument, errcode.Unauthenticated, errcode.PermissionDenied,
		errcode.NotFound, errcode.AlreadyExists, errcode.FailedPrecondition,
		errcode.Unsupported, errcode.ResourceExhausted, errcode.NoDefaultTarget, errcode.CallCycle:
		return message.SendRejected
	default:
		return message.SendUnknown
	}
}

func rejectedMessage(err error) error {
	switch errcode.Of(err) {
	case errcode.PermissionDenied:
		return errors.New("没有向当前会话发送图片的权限。")
	case errcode.Unsupported:
		return errors.New("当前会话不支持这种图片发送方式。")
	case errcode.ResourceExhausted:
		return errors.New("图片发送配额不足，请稍后再试。")
	default:
		return errors.New("平台拒绝了图片消息。")
	}
}

func statusName(s message.SendStatus) string {
	switch s {
	case message.SendAccepted:
		return "accepted"
	case message.SendRejected:
		return "rejected"
	case message.SendPartial:
		return "partial"
	default:
		return "unknown"
	}
}

func workPIDs(works []model.Work) []string {
	pids := make([]string, 0, len(works))
	for _, w := range works {
		pids = append(pids, w.PID)
	}
	return pids
}

func formatPartResults(res *message.SendResult) string {
	if res == nil || len(res.PartResults) == 0 {
		return ""
	}
	parts := make([]string, 0, len(res.PartResults))
	for _, p := range res.PartResults {
		entry := fmt.Sprintf("segs=%v:status=%d", p.SegmentIndexes, int(p.Status))
		if p.Error != nil {
			entry += ":" + p.Error.Error()
		}
		parts = append(parts, entry)
	}
	return strings.Join(parts, ";")
}
