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

// Only confirmed images are charged: 3 of 5 sends succeed, so the user pays 60 of 100.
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
	// The balance covers two images, so a request for three is refused before anything is sent.
	h.Text(chat, user, "/p 3").RequireReply(t, "余额不足：需要 60 金币，现有 40。")
	h.Text(chat, user, "/余额").RequireReply(t, "金币余额：40")
}
