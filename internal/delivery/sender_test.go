package delivery

import (
	"testing"

	"github.com/AlonaBot/AlonaBot/sdk/errcode"
	"github.com/AlonaBot/AlonaBot/sdk/message"
	"github.com/AlonaBot/AlonaBot/sdk/send"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/testutil"
)

type receiptChat struct {
	Conversation
	results []*message.SendResult
	errs    []error
	calls   int
	merged  []bool
}

func (*receiptChat) Session() string { return "test:group:1" }
func (*receiptChat) Err() error      { return nil }

func (c *receiptChat) Send(content message.Content, _ ...send.Options) (*message.SendResult, error) {
	_, isForward := content.(message.ForwardSegment)
	c.merged = append(c.merged, isForward)
	idx := c.calls
	c.calls++
	var res *message.SendResult
	if idx < len(c.results) {
		res = c.results[idx]
	}
	var err error
	if idx < len(c.errs) {
		err = c.errs[idx]
	}
	return res, err
}

func TestDeliveryReceipts(t *testing.T) {
	accepted := &message.SendResult{Status: message.SendAccepted}
	rejected := &message.SendResult{Status: message.SendRejected}
	unknown := &message.SendResult{Status: message.SendUnknown}
	partial := &message.SendResult{Status: message.SendPartial, PartResults: []message.PartResult{
		{Status: message.PartAccepted, SegmentIndexes: []uint32{0}},
		{Status: message.PartRejected, SegmentIndexes: []uint32{1}},
	}}
	works := testutil.Works(3).Works
	items := make([]message.ForwardItem, 3)
	for _, tc := range []struct {
		name            string
		mode            string
		forward         bool
		receipts        []*message.SendResult
		errs            []error
		sent, uncertain int
		firstMerged     bool
		partial, failed bool
		wantCalls       int
	}{
		{"forward_unknown", "forward", true, []*message.SendResult{unknown}, nil, 0, 3, true, false, false, 1},
		{"forward_rejected_no_fallback", "forward", true, []*message.SendResult{rejected}, nil, 0, 0, true, false, true, 1},
		{"forward_disabled_partial", "forward", false, []*message.SendResult{accepted, partial}, nil, 2, 0, false, true, false, 2},
		{"single_unknown", "single", true, []*message.SendResult{accepted, unknown}, nil, 1, 1, false, false, false, 2},
		{"single_rejected", "auto", false, []*message.SendResult{rejected}, nil, 0, 0, false, false, true, 1},
		{"single_nil_receipt_rejected", "single", false, []*message.SendResult{nil}, []error{errcode.PermissionDenied.New("denied")}, 0, 0, false, false, true, 1},
		{"single_nil_receipt_unknown", "single", false, []*message.SendResult{nil}, []error{errcode.Unavailable.New("down")}, 0, 1, false, false, false, 1},
		{"auto_forward_accepted", "auto", true, []*message.SendResult{accepted}, nil, 3, 0, true, false, false, 1},
		{"auto_forward_rejected_fallback_single", "auto", true, []*message.SendResult{rejected, accepted, accepted, accepted}, nil, 3, 0, true, false, false, 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			chat := &receiptChat{results: tc.receipts, errs: tc.errs}
			got, err := sendItems(chat, items, works, tc.forward, Options{SendMode: tc.mode, ForwardThreshold: 1})
			if chat.calls != tc.wantCalls || len(chat.merged) == 0 || chat.merged[0] != tc.firstMerged || got.Partial != tc.partial || (err != nil) != tc.failed || len(got.Sent) != tc.sent || len(got.Uncertain) != tc.uncertain {
				t.Errorf("%s: calls=%d merged=%v got=%+v err=%v", tc.name, chat.calls, chat.merged, got, err)
			}
		})
	}
}
