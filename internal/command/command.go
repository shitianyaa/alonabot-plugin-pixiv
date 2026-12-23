// Package command 处理取图的聊天指令，解析参数并限制使用频率。
package command

import (
	"fmt"
	"log/slog"

	"github.com/AlonaBot/AlonaBot/sdk"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/gallery"
)

type commandArgs struct {
	Query *string `arg:"query,raw"`
}

// handler 执行 imageCommands 中的指令。
type handler struct {
	gallery  *gallery.Gallery
	cooldown cooldown // 所有取图指令共用。
}

// Register 登记 imageCommands 中的全部指令。
func Register(p *sdk.Plugin, g *gallery.Gallery) {
	h := &handler{gallery: g}
	for _, cmd := range imageCommands {
		p.Command(cmd.name).Description(cmd.description).Handle(func(c *sdk.CommandContext, a commandArgs) error {
			raw := ""
			if a.Query != nil {
				raw = *a.Query
			}
			return h.run(c, cmd, raw)
		})
	}
}

func (h *handler) run(c *sdk.CommandContext, cmd imageCommand, raw string) error {
	q, err := cmd.query(raw)
	if err != nil {
		return c.Reply(err.Error())
	}
	if !h.cooldown.admit(c.User(), h.gallery.Config.Cooldown) {
		return c.Reply("取图太频繁，请稍后再试。")
	}
	_, receipt, err := h.gallery.Send(c, q)
	if err != nil {
		if c.Err() != nil {
			return c.Err()
		}
		slog.Warn("Image request was not completed", "command", cmd.name, "error", err)
		return c.Reply(err.Error())
	}
	if receipt.Amount > 0 {
		return c.Reply(fmt.Sprintf("已消费 %d %s，余额 %d。", receipt.Amount, receipt.Currency, receipt.Balance))
	}
	return nil
}
