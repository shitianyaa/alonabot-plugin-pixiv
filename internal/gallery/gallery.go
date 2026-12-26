// Package gallery 完成一次取图请求：排队、确认余额、找图、发送，再按送达张数扣款，
// 并统一提供只读作品查询、画师查询和会话上下文信息。
//
// 聊天指令和 Agent 工具都通过它取图，因此规则和收费始终一致。
package gallery

import (
	"errors"
	"sync"

	sdkconfig "github.com/AlonaBot/AlonaBot/sdk/config"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/billing"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/config"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/delivery"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/download"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/model"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/service"
)

// Gallery 处理各入口的取图与查询请求，可以并发使用。Service 和 Config 在插件启动时写入，之后只读。
type Gallery struct {
	Service *service.Service
	Config  config.Global
	queue   queue

	mu      sync.Mutex
	recent  map[string][]model.Work // 会话最近一次成功发出的作品摘要。
	cursors map[string]*cursorState // 只读查询的有界内存分页游标。
}

// Conversation 是发起取图的会话，指令和工具的上下文都满足。
type Conversation interface {
	delivery.Conversation
	User() string // 没有触发用户时为空，此时不排队也不收费。
	Config() sdkconfig.Config
}

// SendOptions 描述单次发送的可选覆盖项。零值沿用会话默认设置。
type SendOptions struct {
	SendMode     string                // auto/空串按阈值，single 直发，forward 合并转发。
	Targets      []model.ArtworkTarget // 非空时按顺序逐个获取指定作品页。
	MaxSizeBytes int64                 // > 0 时仅允许收紧单图大小上限。
}

// Send 按查询找图并发到会话，返回确认送达的作品和扣款结果。错误文字可以直接展示给用户。
func (g *Gallery) Send(c Conversation, q model.Query) ([]model.Work, billing.Receipt, error) {
	return g.SendWithOptions(c, q, SendOptions{})
}

// SendWithOptions 按查询与发送选项取图并发送到会话。
func (g *Gallery) SendWithOptions(c Conversation, q model.Query, opts SendOptions) ([]model.Work, billing.Receipt, error) {
	cfg, err := g.Config.Resolve(c.Config())
	if err != nil {
		return nil, billing.Receipt{}, err
	}
	if opts.MaxSizeBytes > 0 && (cfg.Search.MaxBytes == 0 || opts.MaxSizeBytes < cfg.Search.MaxBytes) {
		cfg.Search.MaxBytes = opts.MaxSizeBytes
	}

	targets := dedupeTargets(opts.Targets)
	requested := q.Count
	if len(targets) > 0 {
		requested = len(targets)
	}
	if requested < 1 {
		requested = 1
	}

	// 1. 同一用户依次处理，确认余额足够后再找图。
	if user := c.User(); user != "" {
		leave, err := g.queue.enter(c, user)
		if err != nil {
			return nil, billing.Receipt{}, err
		}
		defer leave()
	}
	account, err := billing.Open(c, c.User(), g.Config.Price, min(requested, cfg.Search.Limit))
	if err != nil {
		return nil, billing.Receipt{}, err
	}

	// 2. 找图并下载，结束后清理临时文件。
	cfg.Search.Session = c.Session()
	pics, err := g.collect(c, q, targets, cfg.Search)
	if err != nil {
		return nil, billing.Receipt{}, err
	}
	defer func() {
		for _, pic := range pics {
			pic.Remove()
		}
	}()

	// 3. 发送。没有发出时允许会话再次选中这些作品，发出后按确认的张数扣款。
	sent, err := delivery.Send(c, pics, requested, delivery.Options{
		MaxCount:         cfg.Search.Limit,
		ForwardThreshold: cfg.Threshold,
		SendMode:         opts.SendMode,
		ShowInfo:         g.Config.ShowInfo,
	})
	if err != nil {
		for _, pic := range pics {
			g.Service.Release(c.Session(), pic.Work)
		}
		return nil, billing.Receipt{}, err
	}
	if len(sent) > 0 {
		g.recordRecent(c.Session(), sent)
	}
	return sent, account.Charge(c, len(sent)), nil
}

func (g *Gallery) collect(c Conversation, q model.Query, targets []model.ArtworkTarget, cfg service.Options) ([]download.Picture, error) {
	if len(targets) == 0 {
		return g.Service.Collect(c, q, cfg)
	}
	limit := min(len(targets), cfg.Limit)
	var pics []download.Picture
	var lastErr error
	for _, target := range targets[:limit] {
		tq := model.Query{
			Mode:      model.Artwork,
			PID:       target.PID,
			Page:      max(target.Page, 1),
			Count:     1,
			Selection: q.Selection,
		}
		got, err := g.Service.Collect(c, tq, cfg)
		if err != nil {
			lastErr = err
			continue
		}
		pics = append(pics, got...)
	}
	if len(pics) == 0 {
		if lastErr != nil {
			return nil, lastErr
		}
		return nil, errors.New("没有找到符合条件的可发图片。")
	}
	return pics, nil
}

func dedupeTargets(raw []model.ArtworkTarget) []model.ArtworkTarget {
	if len(raw) == 0 {
		return nil
	}
	seen := make(map[model.ArtworkTarget]bool, len(raw))
	out := make([]model.ArtworkTarget, 0, len(raw))
	for _, item := range raw {
		if item.PID == "" {
			continue
		}
		page := max(item.Page, 1)
		t := model.ArtworkTarget{PID: item.PID, Page: page}
		if !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	return out
}
