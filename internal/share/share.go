// Package share 实现 artwork 包声明的素材接口，供其他插件取得全年龄竖图。
package share

import (
	"context"
	"os"

	"github.com/AlonaBot/AlonaBot/sdk"
	"github.com/AlonaBot/AlonaBot/sdk/errcode"
	"github.com/AlonaBot/AlonaBot/sdk/media"
	"github.com/AlonaBot/AlonaBot/sdk/permission/caller"

	"github.com/shitianyaa/alonabot-plugin-pixiv/artwork"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/download"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/gallery"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/model"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/provider"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/service"
)

// quality 足够用在卡片上，原图只会让调用方等得更久。
const quality = "large"

// Register 登记素材接口。
func Register(p *sdk.Plugin, g *gallery.Gallery) {
	p.RPC(artwork.Get).Permission(caller.Any).Handle(func(c *sdk.RPCContext, in artwork.Request) (artwork.Response, error) {
		return get(c, g, in)
	})
}

// get 按调用方所在会话的规则取一张图。它不排队、不收费，也不影响会话的去重记录。
func get(c *sdk.RPCContext, g *gallery.Gallery, in artwork.Request) (artwork.Response, error) {
	cfg, err := g.Config.Resolve(c.Config())
	if err != nil {
		return artwork.Response{}, errcode.FailedPrecondition.New(err.Error())
	}
	opts := cfg.Search
	opts.Adult, opts.Quality = false, quality
	pic, err := find(c, g.Service, in, opts)
	if err != nil {
		if c.Err() != nil {
			return artwork.Response{}, c.Err()
		}
		return artwork.Response{}, errcode.NotFound.New(err.Error())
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
		PID: w.PID, Page: w.Page, Title: w.Title, Author: w.Author, URL: w.URL, Source: string(pic.Source), Tags: append([]string{}, w.Tags...), AI: w.AI, Manga: w.Manga,
	}}, nil
}

// find 重新下载 in.Previous，没有指定时找一张新的竖图。
func find(ctx context.Context, s *service.Service, in artwork.Request, opts service.Options) (download.Picture, error) {
	if r := in.Previous; r != nil {
		return s.Reload(ctx, model.Work{
			PID: r.PID, Page: r.Page, Title: r.Title, Author: r.Author, URL: r.URL, Tags: r.Tags, AI: r.AI, Manga: r.Manga,
		}, provider.ID(r.Source), opts)
	}
	pics, err := s.Collect(ctx, model.Query{Mode: model.Search, Tag: in.Tags, Count: 1, Page: 1, Portrait: true}, opts.Exclude(in.Exclude))
	if err != nil {
		return download.Picture{}, err
	}
	return pics[0], nil
}
