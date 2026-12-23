//go:build !windows || alonabot_integration

package plugin

import (
	"context"
	"strings"
	"testing"

	"github.com/AlonaBot/AlonaBot/plugintest"
	"github.com/AlonaBot/AlonaBot/sdk/errcode"
	"github.com/AlonaBot/AlonaBot/sdk/message"
	walletplugin "github.com/shitianyaa/alonabot-plugin-wallet"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/testutil"
)

// 只为确认送达的图片付费：5 张中有 3 张成功，从 100 中扣除 60。
func TestChargesConfirmedImages(t *testing.T) {
	p, images := withService(testutil.Fake(t, 5)), 0
	h := plugintest.New(t).Plugin(walletplugin.New()).Plugin(p).
		Config(p, `{"rate_limit_seconds":0,"forward_threshold":20}`).
		Operations(plugintest.Behavior{Send: func(_ context.Context, c plugintest.Call) (*message.SendResult, *errcode.Error) {
			if strings.Contains(c.Chain.Text(), "PID") {
				if images++; images > 3 {
					c.SendResult.Status = message.SendUnknown
					return c.SendResult, errcode.Unavailable.New("unconfirmed")
				}
			}
			return c.SendResult, nil
		}}).Start()
	chat, user := plugintest.Group("room"), plugintest.User{ID: "alice"}
	r := h.Text(chat, user, "/p 5")
	if last := r.Sends[len(r.Sends)-1].Text(); last != "已消费 60 金币，余额 40。" {
		t.Fatal(last)
	}
	// 余额只够两张，请求三张时不发图。
	h.Text(chat, user, "/p 3").RequireReply(t, "余额不足：需要 60 金币，现有 40。")
	h.Text(chat, user, "/余额").RequireReply(t, "金币余额：40")
}
