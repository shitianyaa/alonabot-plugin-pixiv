// Package billing charges the wallet for images that were confirmed as sent.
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

// Account pays for one request. The zero value is free of charge.
type Account struct {
	user  string
	price int64
}

// Receipt describes a completed charge. Amount is 0 when nothing was charged.
type Receipt struct {
	Amount, Balance int64
	Currency        string
}

// Open checks that the user can afford count images. Requests without a user,
// a price or an installed wallet are free.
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

// Charge debits the images that were confirmed as sent. The images are already
// delivered, so a failed debit is logged and they stay free.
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
