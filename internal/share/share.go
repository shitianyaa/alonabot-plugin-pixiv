// Package share 实现 artwork 包声明的素材接口，供其他插件取得全年龄竖图。
package share

import (
	"os"

	"github.com/AlonaBot/AlonaBot/sdk"
	"github.com/AlonaBot/AlonaBot/sdk/media"
	"github.com/AlonaBot/AlonaBot/sdk/permission/caller"

	"github.com/shitianyaa/alonabot-plugin-pixiv/artwork"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/gallery"
)

// Register 登记素材接口。
func Register(p *sdk.Plugin, g *gallery.Gallery) {
	p.RPC(artwork.Get).Permission(caller.Any).Handle(func(c *sdk.RPCContext, in artwork.Request) (artwork.Response, error) {
		return get(c, g, in)
	})
}

// get 按调用方所在会话的规则取一张图。它不排队，也不影响会话的去重记录。
func get(c *sdk.RPCContext, g *gallery.Gallery, in artwork.Request) (artwork.Response, error) {
	pic, err := g.FetchArtwork(c, c.Config(), in)
	if err != nil {
		return artwork.Response{}, err
	}
	defer pic.Remove()

	// 只授权调用方读取这份媒体。
	f, err := os.Open(pic.Path)
	if err != nil {
		return artwork.Response{}, err
	}
	defer f.Close()
	ref, err := media.Upload(c, f, pic.MIME)
	if err != nil {
		return artwork.Response{}, err
	}
	token, err := media.Grant(c, ref.Token, c.Caller())
	if err != nil {
		return artwork.Response{}, err
	}
	w := pic.Work
	return artwork.Response{Media: token, Artwork: artwork.Reference{
		PID: w.PID, Page: w.Page, Title: w.Title, Author: w.Author,
		URL: w.URL, Source: string(pic.Source), Tags: append([]string{}, w.Tags...), AI: w.AI, Manga: w.Manga,
	}}, nil
}
