// Package gallery 完成一次取图请求：排队、确认余额、找图、发送，再按送达张数扣款。
//
// 聊天指令和 Agent 工具都通过它取图，因此规则和收费始终一致。
package gallery

import (
	sdkconfig "github.com/AlonaBot/AlonaBot/sdk/config"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/billing"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/config"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/delivery"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/model"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/service"
)

// Gallery 处理各入口的取图请求，可以并发使用。Service 和 Config 在插件启动时写入，之后只读。
type Gallery struct {
	Service *service.Service
	Config  config.Global
	queue   queue
}

// Conversation 是发起取图的会话，指令和工具的上下文都满足。
type Conversation interface {
	delivery.Conversation
	User() string // 没有触发用户时为空，此时不排队也不收费。
	Config() sdkconfig.Config
}

// Send 按查询找图并发到会话，返回确认送达的作品和扣款结果。错误文字可以直接展示给用户。
func (g *Gallery) Send(c Conversation, q model.Query) ([]model.Work, billing.Receipt, error) {
	cfg, err := g.Config.Resolve(c.Config())
	if err != nil {
		return nil, billing.Receipt{}, err
	}

	// 1. 同一用户依次处理，确认余额足够后再找图。
	if user := c.User(); user != "" {
		leave, err := g.queue.enter(c, user)
		if err != nil {
			return nil, billing.Receipt{}, err
		}
		defer leave()
	}
	account, err := billing.Open(c, c.User(), g.Config.Price, min(q.Count, cfg.Search.Limit))
	if err != nil {
		return nil, billing.Receipt{}, err
	}

	// 2. 找图并下载，结束后清理临时文件。
	cfg.Search.Session = c.Session()
	pics, err := g.Service.Collect(c, q, cfg.Search)
	if err != nil {
		return nil, billing.Receipt{}, err
	}
	defer func() {
		for _, pic := range pics {
			pic.Remove()
		}
	}()

	// 3. 发送。没有发出时允许会话再次选中这些作品，发出后按确认的张数扣款。
	sent, err := delivery.Send(c, pics, q.Count, delivery.Options{
		MaxCount:         cfg.Search.Limit,
		ForwardThreshold: cfg.Threshold,
		ShowInfo:         g.Config.ShowInfo,
	})
	if err != nil {
		for _, pic := range pics {
			g.Service.Release(c.Session(), pic.Work)
		}
		return nil, billing.Receipt{}, err
	}
	return sent, account.Charge(c, len(sent)), nil
}
