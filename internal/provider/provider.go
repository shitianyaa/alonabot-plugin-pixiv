package provider

import (
	"context"
	"errors"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/model"
)

type ID string

const (
	Lolicon ID = "lolicon"
	Pixiv   ID = "pixiv"
)

type Provider interface {
	Fetch(context.Context, model.Query, string) (model.Batch, error)
}

var (
	ErrAPI  = errors.New("图源请求失败")
	ErrPage = errors.New("指定页不存在或不可用")
	ErrAuth = errors.New("Pixiv 认证失败，请检查 Token")
)
