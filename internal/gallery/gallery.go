// Package gallery 完成一次取图请求：排队、找图并发送到会话，
// 并统一提供只读作品查询、画师查询和会话上下文信息。
//
// 聊天指令和 Agent 工具都通过它取图，因此规则始终一致。
package gallery

import (
	"slices"
	"sync"

	sdkconfig "github.com/AlonaBot/AlonaBot/sdk/config"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/config"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/delivery"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/model"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/service"
)

// Gallery 处理各入口的取图与查询请求，可以并发使用。Service 和 Config 在插件启动时写入，之后只读。
type Gallery struct {
	Service *service.Service
	Config  config.Global
	queue   queue

	mu      sync.Mutex
	recent  map[string]recentEntry  // 会话最近一次成功发出的作品摘要。
	cursors map[string]*cursorState // 只读查询的有界内存分页游标。
}

// Conversation 是发起取图的会话，指令和工具的上下文都满足。
type Conversation interface {
	delivery.Conversation
	User() string // 没有触发用户时为空，此时不排队。
	Config() sdkconfig.Config
}

// SendOptions 描述单次发送的可选覆盖项。零值沿用会话默认设置。
type SendOptions struct {
	SendMode     string                // auto/空串按阈值，single 直发，forward 合并转发。
	Targets      []model.ArtworkTarget // 非空时按顺序逐个获取指定作品页。
	MaxSizeBytes int64                 // > 0 时仅允许收紧单图大小上限。
}

// Send 按查询找图并发到会话，返回确认送达的作品。错误文字可以直接展示给用户。
func (g *Gallery) Send(c Conversation, q model.Query) ([]model.Work, error) {
	result, err := g.SendWithOptions(c, q, SendOptions{})
	return result.Sent, err
}

// SendWithOptions 按查询与发送选项取图并发送到会话。
func (g *Gallery) SendWithOptions(c Conversation, q model.Query, opts SendOptions) (delivery.Result, error) {
	cfg, err := g.Config.Resolve(c.Config())
	if err != nil {
		return delivery.Result{}, err
	}
	if opts.MaxSizeBytes > 0 && (cfg.Search.MaxBytes == 0 || opts.MaxSizeBytes < cfg.Search.MaxBytes) {
		cfg.Search.MaxBytes = opts.MaxSizeBytes
	}

	targets := opts.Targets
	requested := q.Count
	if len(targets) > 0 {
		requested = len(targets)
	}
	if requested < 1 {
		requested = 1
	}

	// 1. 同一用户依次处理，避免并发重复占用。
	if user := c.User(); user != "" {
		leave, err := g.queue.enter(c, user)
		if err != nil {
			return delivery.Result{}, err
		}
		defer leave()
	}

	// 2. 找图并下载，结束后清理临时文件。
	cfg.Search.Session = c.Session()
	pics, err := g.Service.CollectTargets(c, q, targets, cfg.Search)
	if err != nil {
		return delivery.Result{}, err
	}
	var result delivery.Result
	defer func() {
		for _, pic := range pics {
			pic.Remove()
			same := func(w model.Work) bool { return w.PID == pic.Work.PID && w.Page == pic.Work.Page }
			g.Service.Finish(cfg.Search.Session, pic.Work, slices.ContainsFunc(result.Sent, same) || slices.ContainsFunc(result.Uncertain, same))
		}
	}()

	// 3. 发送。没有发出时允许会话再次选中这些作品。
	result, err = delivery.Send(c, pics, requested, delivery.Options{
		MaxCount:         cfg.Search.Limit,
		ForwardThreshold: cfg.Threshold,
		SendMode:         opts.SendMode,
		ShowInfo:         g.Config.ShowInfo,
	})
	g.recordRecent(cfg.Search.Session, result.Sent)
	return result, err
}
