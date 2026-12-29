package gallery

import (
	"context"

	sdkconfig "github.com/AlonaBot/AlonaBot/sdk/config"
	"github.com/AlonaBot/AlonaBot/sdk/errcode"

	"github.com/shitianyaa/alonabot-plugin-pixiv/artwork"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/download"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/model"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/provider"
)

// FetchArtwork 按会话规则获取全年龄竖图，不排队、不占用会话去重。成功后调用方须调用 Picture.Remove。
func (g *Gallery) FetchArtwork(ctx context.Context, settings sdkconfig.Config, req artwork.Request) (download.Picture, error) {
	cfg, err := g.Config.Resolve(settings)
	if err != nil {
		return download.Picture{}, errcode.FailedPrecondition.New(err.Error())
	}
	opts := cfg.Search
	opts.Adult = false
	opts.Quality = "large" // 卡片无需下载原图。

	var pic download.Picture
	if r := req.Previous; r != nil {
		pic, err = g.Service.Reload(ctx, model.Work{
			PID: r.PID, Page: r.Page, Title: r.Title, Author: r.Author, URL: r.URL,
			Tags: r.Tags, AI: r.AI, Manga: r.Manga,
		}, provider.ID(r.Source), opts)
	} else {
		var pics []download.Picture
		pics, err = g.Service.Collect(ctx, model.Query{
			Mode: model.Search, Tag: req.Tags, Count: 1, Page: 1, Portrait: true,
		}, opts.Exclude(req.Exclude))
		if err == nil {
			pic = pics[0]
		}
	}
	if err != nil {
		if ctx.Err() != nil {
			return download.Picture{}, ctx.Err()
		}
		return download.Picture{}, errcode.NotFound.New(err.Error())
	}
	return pic, nil
}
