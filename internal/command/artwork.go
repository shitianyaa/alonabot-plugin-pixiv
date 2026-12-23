package command

import (
	"os"

	"github.com/AlonaBot/AlonaBot/sdk"
	"github.com/AlonaBot/AlonaBot/sdk/errcode"
	"github.com/AlonaBot/AlonaBot/sdk/media"
	"github.com/AlonaBot/AlonaBot/sdk/rpc"

	"github.com/shitianyaa/alonabot-plugin-pixiv/artwork"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/download"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/model"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/provider"
)

// artworkQuality is large enough for a card. Originals would only slow down the caller.
const artworkQuality = "large"

func (b *Handler) registerArtwork(p *sdk.Plugin) {
	p.RPC(artwork.Get).Access(rpc.AccessPublic).Handle(b.artwork)
}

func (b *Handler) artwork(c *sdk.RPCContext, in artwork.Request) (artwork.Response, error) {
	cfg, err := b.Config.Resolve(c.Config())
	if err != nil {
		return artwork.Response{}, errcode.FailedPrecondition.New(err.Error())
	}
	opts := cfg.Search
	opts.Adult, opts.Quality = false, artworkQuality

	// 1. Reload the caller's artwork, or look for a new one.
	var pic download.Picture
	if r := in.Previous; r != nil {
		pic, err = b.Service.Reload(c, model.Work{
			PID: r.PID, Page: r.Page, Title: r.Title, Author: r.Author, URL: r.URL, Tags: r.Tags, AI: r.AI, Manga: r.Manga,
		}, provider.ID(r.Source), opts)
	} else {
		var pics []download.Picture
		pics, err = b.Service.Collect(c, model.Query{Command: "p", Tag: in.Tags, Count: 1, Page: 1, Portrait: true}, opts.Exclude(in.Exclude))
		if err == nil {
			pic = pics[0]
		}
	}
	if err != nil {
		if c.Err() != nil {
			return artwork.Response{}, c.Err()
		}
		return artwork.Response{}, errcode.NotFound.New(err.Error())
	}
	defer pic.Remove()

	// 2. Hand the file to the caller only.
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
