// Package billing 按确认送达的张数从钱包扣款。没有安装钱包时取图免费。
package billing

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"

	"github.com/AlonaBot/AlonaBot/sdk/rpc"
	"github.com/shitianyaa/alonabot-plugin-wallet/wallet"
)

var errUnavailable = errors.New("钱包暂时不可用，请稍后再试。")

// Account 为一次取图付款，零值表示免费。
type Account struct {
	user  string
	price int64
}

// Receipt 是扣款结果，没有扣款时 Amount 为 0。
type Receipt struct {
	Amount, Balance int64
	Currency        string
}

// Open 确认用户付得起 count 张图片。没有触发用户、价格为 0 或没有安装钱包时免费。
// 钱包已安装但无法访问时返回错误，文字可以直接展示给用户。
func Open(ctx context.Context, user string, price int64, count int) (Account, error) {
	if user == "" || price == 0 {
		return Account{}, nil
	}
	services, err := rpc.Discover(ctx, rpc.Filter{})
	if err != nil {
		slog.Warn("Could not look up the wallet service, the image request was refused", "error", err)
		return Account{}, errUnavailable
	}
	linked := false
	for _, s := range services {
		linked = linked || s.Target == wallet.BalanceTarget
	}
	if !linked {
		return Account{}, nil
	}
	have, err := wallet.Balance.Call(ctx, wallet.BalanceRequest{User: user})
	if err != nil {
		slog.Warn("Could not read the wallet balance, the image request was refused", "error", err)
		return Account{}, errUnavailable
	}
	if need := price * int64(count); have.Balance < need {
		return Account{}, fmt.Errorf("余额不足：需要 %d %s，现有 %d。", need, have.Currency, have.Balance)
	}
	return Account{user: user, price: price}, nil
}

// Charge 按确认送达的张数扣款。图片已经发出，因此扣款失败时只记录日志，不再补扣。
func (a Account) Charge(ctx context.Context, sent int) Receipt {
	if a.price == 0 || sent == 0 {
		return Receipt{}
	}
	amount := a.price * int64(sent)
	r, err := wallet.Debit.Call(ctx, wallet.Transaction{User: a.user, Key: rand.Text(), Amount: amount, Reason: fmt.Sprintf("取图 %d 张", sent)})
	if err != nil || !r.Applied {
		slog.Warn("Images were sent but the wallet did not confirm the charge", "amount", amount, "applied", r.Applied, "error", err)
		return Receipt{}
	}
	return Receipt{Amount: amount, Balance: r.Balance, Currency: r.Currency}
}
