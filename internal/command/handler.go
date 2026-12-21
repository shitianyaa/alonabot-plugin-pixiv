package command

import (
	"github.com/AlonaBot/AlonaBot/sdk"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/config"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/delivery"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/service"
)

type commandArgs struct {
	Query *string `arg:"query,raw"`
}

type Handler struct {
	Service  *service.Service
	Config   config.Global
	cooldown cooldown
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
}

func (b *Handler) handle(c *sdk.CommandContext, name, raw string) error {
	q, err := parse(name, raw)
	if err != nil {
		return c.Reply(err.Error())
	}
	cfg, err := b.Config.Resolve(c.Config())
	if err != nil {
		return c.Reply(err.Error())
	}
	if !b.cooldown.admit(c.User(), b.Config.Cooldown) {
		return c.Reply("取图太频繁，请稍后再试。")
	}
	pics, err := b.Service.Collect(c, q, cfg.Search)
	if err != nil {
		if c.Err() != nil {
			return c.Err()
		}
		c.Logger().Warn("取图未完成", "command", name, "reason", err.Error())
		return c.Reply(err.Error())
	}
	defer func() {
		for _, pic := range pics {
			pic.Remove()
		}
	}()
	return delivery.Send(c, pics, q.Count, delivery.Options{
		MaxCount:         cfg.Search.Limit,
		ForwardThreshold: cfg.Threshold,
		ShowInfo:         b.Config.ShowInfo,
	})
}
