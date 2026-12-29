// Package command 处理取图的聊天指令，解析参数并限制使用频率。
package command

import (
	"fmt"
	"log/slog"
	"strings"
	"time"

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
	start := time.Now()
	parsed, err := cmd.parseRaw(raw)
	if err != nil {
		return c.Reply(err.Error())
	}
	if !h.cooldown.admit(c.User(), h.gallery.Config.Cooldown) {
		return c.Reply("取图太频繁，请稍后再试。")
	}
	if parsed.searchUser != "" {
		return h.replyUsers(c, parsed.searchUser)
	}
	result, err := h.gallery.SendWithOptions(c, parsed.query, gallery.SendOptions{})
	if err != nil {
		if c.Err() != nil {
			slog.Warn("Image command context ended before completion",
				"command", cmd.name, "session", c.Session(), "mode", string(parsed.query.Mode),
				"ctx_err", c.Err(), "error", err, "elapsed_ms", time.Since(start).Milliseconds())
			return c.Err()
		}
		slog.Warn("Image request was not completed",
			"command", cmd.name, "session", c.Session(), "mode", string(parsed.query.Mode),
			"error", err, "elapsed_ms", time.Since(start).Milliseconds())
		return c.Reply(err.Error())
	}
	if len(result.Sent) == 0 && len(result.Uncertain) > 0 {
		slog.Warn("Image command finished with unconfirmed delivery",
			"command", cmd.name, "session", c.Session(), "mode", string(parsed.query.Mode),
			"uncertain", len(result.Uncertain), "elapsed_ms", time.Since(start).Milliseconds())
		if c.Err() != nil {
			return c.Err()
		}
		return c.Reply("图片发送状态未确认，为避免重复未自动重发。")
	}
	slog.Info("Image command completed",
		"command", cmd.name, "session", c.Session(), "mode", string(parsed.query.Mode),
		"sent", len(result.Sent), "uncertain", len(result.Uncertain),
		"partial", result.Partial, "elapsed_ms", time.Since(start).Milliseconds())
	return nil
}

func (h *handler) replyUsers(c *sdk.CommandContext, word string) error {
	users, _, err := h.gallery.SearchUsers(c, word, "", 5)
	if err != nil {
		if c.Err() != nil {
			slog.Warn("User search context ended before completion", "command", "pa", "session", c.Session(), "ctx_err", c.Err(), "error", err)
			return c.Err()
		}
		slog.Warn("User search was not completed", "command", "pa", "session", c.Session(), "error", err)
		return c.Reply(err.Error())
	}
	if len(users) == 0 {
		return c.Reply("没有找到匹配的画师。")
	}
	lines := []string{fmt.Sprintf("找到以下画师（关键词：%s）：", word)}
	for _, u := range users {
		line := fmt.Sprintf("- %s（ID: %s", u.Name, u.ID)
		if u.Account != "" {
			line += "，账号: " + u.Account
		}
		line += "）"
		lines = append(lines, line)
	}
	lines = append(lines, fmt.Sprintf("发送 /pa %s 3 获取该画师的作品。", users[0].ID))
	return c.Reply(strings.Join(lines, "\n"))
}
