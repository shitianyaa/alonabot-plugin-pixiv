package command

import (
	"fmt"
	"log/slog"

	"github.com/AlonaBot/AlonaBot/sdk"
	sdkconfig "github.com/AlonaBot/AlonaBot/sdk/config"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/billing"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/config"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/delivery"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/model"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/service"
)

type commandArgs struct {
	Query *string `arg:"query,raw"`
}

type Handler struct {
	Service  *service.Service
	Config   config.Global
	cooldown cooldown
	queue    queue
}

func (b *Handler) Register(p *sdk.Plugin) {
	for _, cmd := range []struct{ name, description string }{
		{"p", "Find random illustrations by optional tags and count"},
		{"pd", "Get one Pixiv artwork page by ID or URL"},
		{"pr", "Browse the daily, weekly or monthly Pixiv ranking"},
	} {
		p.Command(cmd.name).Description(cmd.description).Handle(func(c *sdk.CommandContext, a commandArgs) error {
			raw := ""
			if a.Query != nil {
				raw = *a.Query
			}
			return b.handle(c, cmd.name, raw)
		})
	}
	b.registerTool(p)
	b.registerArtwork(p)
}

func (b *Handler) handle(c *sdk.CommandContext, name, raw string) error {
	q, err := parse(name, raw)
	if err != nil {
		return c.Reply(err.Error())
	}
	if !b.cooldown.admit(c.User(), b.Config.Cooldown) {
		return c.Reply("取图太频繁，请稍后再试。")
	}
	_, receipt, err := b.fetch(c, q)
	if err != nil {
		if c.Err() != nil {
			return c.Err()
		}
		slog.Warn("Image request was not completed", "command", name, "error", err)
		return c.Reply(err.Error())
	}
	if receipt.Amount > 0 {
		return c.Reply(fmt.Sprintf("已消费 %d %s，余额 %d。", receipt.Amount, receipt.Currency, receipt.Balance))
	}
	return nil
}

// conversation is implemented by command and tool contexts.
type conversation interface {
	delivery.Conversation
	User() string
	Config() sdkconfig.Config
}

// fetch finds, sends and charges for images. It returns the works confirmed as
// sent. Errors carry text that can be shown to the user.
func (b *Handler) fetch(c conversation, q model.Query) ([]model.Work, billing.Receipt, error) {
	cfg, err := b.Config.Resolve(c.Config())
	if err != nil {
		return nil, billing.Receipt{}, err
	}
	if user := c.User(); user != "" {
		leave, err := b.queue.enter(c, user)
		if err != nil {
			return nil, billing.Receipt{}, err
		}
		defer leave()
	}
	account, err := billing.Open(c, c.User(), b.Config.Price, min(q.Count, cfg.Search.Limit))
	if err != nil {
		return nil, billing.Receipt{}, err
	}
	cfg.Search.Session = c.Session()
	pics, err := b.Service.Collect(c, q, cfg.Search)
	if err != nil {
		return nil, billing.Receipt{}, err
	}
	defer func() {
		for _, pic := range pics {
			pic.Remove()
		}
	}()
	sent, err := delivery.Send(c, pics, q.Count, delivery.Options{
		MaxCount:         cfg.Search.Limit,
		ForwardThreshold: cfg.Threshold,
		ShowInfo:         b.Config.ShowInfo,
	})
	if err != nil {
		for _, pic := range pics {
			b.Service.Release(c.Session(), pic.Work)
		}
		return nil, billing.Receipt{}, err
	}
	return sent, account.Charge(c, len(sent)), nil
}
