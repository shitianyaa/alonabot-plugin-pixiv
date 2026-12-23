package delivery

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/AlonaBot/AlonaBot/sdk/adapter"
	"github.com/AlonaBot/AlonaBot/sdk/errcode"
	"github.com/AlonaBot/AlonaBot/sdk/message"
	onebot "github.com/AlonaBot/alonabot-adapter-onebot11"
	"github.com/AlonaBot/alonabot-adapter-onebot11/onebottest"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/testutil"
)

type testCore struct{ adapter.Core }

func (testCore) MediaURL(_ context.Context, token, base string) (string, time.Time, error) {
	return "https://media.invalid/" + token, time.Now().Add(time.Minute), nil
}

func (testCore) ReportFailure(context.Context, *errcode.Error) error { return nil }

func (testCore) ReportConnection(context.Context, *errcode.Error) error { return nil }

func TestOneBotWire(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	server := onebottest.NewServer(t, "")
	server.SetLogin(42, "Demo")
	for _, name := range []string{"send_msg", "send_group_forward_msg", "send_private_forward_msg"} {
		server.Respond(name, func(map[string]any) (string, int, any) { return "ok", 0, map[string]any{"message_id": 101} })
	}
	data, _ := json.Marshal(map[string]string{"ws_url": server.URL()})
	instance, err := onebot.New().Start(adapter.NewContext(ctx, adapter.StartRequest{InstanceID: "test", ConfigJSON: data}, testCore{}))
	if err != nil {
		t.Fatal(err)
	}
	defer instance.Stop(context.Background())
	items := []message.ForwardItem{}
	for i := 1; i <= 2; i++ {
		items = append(items, message.ForwardItem{Chain: artworkChain(testutil.Works(i).Works[i-1], message.Image(message.MediaSource{MediaRef: fmt.Sprintf("pic%d", i)}), true)})
	}
	group := message.SID("test", message.ChatGroup, "9", "")
	private := message.SID("test", message.ChatPrivate, "19", "")
	for _, tc := range []struct {
		sid    string
		chain  message.Chain
		action string
	}{
		{group, items[0].Chain, "send_msg"},
		{group, message.Chain{message.Forward(items...)}, "send_group_forward_msg"},
		{private, message.Chain{message.Forward(items...)}, "send_private_forward_msg"},
	} {
		res, e := instance.SendChain(ctx, tc.sid, tc.chain)
		if e != nil || res.Status != message.SendAccepted {
			t.Fatalf("%s: %v", tc.action, e)
		}
		calls := server.Calls()
		got := calls[len(calls)-1]
		payload := fmt.Sprint(got.Params)
		if got.Action != tc.action || !strings.Contains(payload, "https://media.invalid/pic1") || !strings.Contains(payload, "PID 1") {
			t.Fatal(got)
		}
		if tc.action != "send_msg" && strings.Index(payload, "PID 2") <= strings.Index(payload, "PID 1") {
			t.Fatal(payload)
		}
	}
}
