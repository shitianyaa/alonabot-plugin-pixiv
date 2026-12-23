// Package agent 为 Agent 提供取图工具，规则和收费与聊天指令一致。
package agent

import (
	"cmp"

	"github.com/AlonaBot/AlonaBot/sdk"
	"github.com/AlonaBot/AlonaBot/sdk/errcode"
	"github.com/AlonaBot/AlonaBot/sdk/permission/caller"
	"github.com/AlonaBot/AlonaBot/sdk/tool"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/gallery"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/model"
)

const description = "查找 Pixiv 插画并直接发到当前会话。每张图都可能向用户收费，只在用户明确要图时调用。" +
	"按关键词搜索用 tags，指定作品用 artwork_id，看榜单用 ranking，三项都不填则随机取图。" +
	"调用返回时图片已经发到会话，不要重复发送。实际张数少于请求时也不要再次调用。"

// Input 用关键词、作品 ID 或榜单选择图片，三者最多填一项。
type Input struct {
	Tags      string `json:"tags,omitempty" jsonschema:"空格分隔的关键词，需要同时匹配，最多 48 个字符"`
	ArtworkID string `json:"artwork_id,omitempty" jsonschema:"Pixiv 作品 ID 或链接"`
	Page      int    `json:"page,omitempty" jsonschema:"作品的页码，从 1 开始"`
	Ranking   string `json:"ranking,omitempty" jsonschema:"Pixiv 榜单，可选 day、week 或 month"`
	Count     int    `json:"count,omitempty" jsonschema:"图片张数，默认 1"`
}

// Artwork 是确认送达的一张作品。
type Artwork struct {
	PID    string `json:"pid"`
	Title  string `json:"title"`
	Author string `json:"author"`
}

// Output 告诉模型发出了哪些图片，以及用户付了多少钱。
type Output struct {
	Sent     []Artwork `json:"sent"`
	Charged  int64     `json:"charged"`
	Balance  int64     `json:"balance,omitempty"`
	Currency string    `json:"currency,omitempty"`
}

// Register 登记取图工具。
func Register(p *sdk.Plugin, g *gallery.Gallery) {
	p.Tool("get_pixiv_image").Description(description).Effect(tool.Write).Permission(caller.Any).
		Handle(func(c *sdk.ToolContext, in Input) (Output, error) {
			out := Output{Sent: []Artwork{}}
			q, err := in.query()
			if err != nil {
				return out, err
			}
			if c.Session() == "" {
				return out, errcode.NoDefaultTarget.New("当前没有可以接收图片的会话")
			}
			works, receipt, err := g.Send(c, q)
			if err != nil {
				if c.Err() != nil {
					return out, c.Err()
				}
				return out, errcode.FailedPrecondition.New(err.Error())
			}
			for _, w := range works {
				out.Sent = append(out.Sent, Artwork{PID: w.PID, Title: w.Title, Author: w.Author})
			}
			out.Charged, out.Balance, out.Currency = receipt.Amount, receipt.Balance, receipt.Currency
			return out, nil
		})
}

// query 校验模型给出的参数并转成查询条件。
func (in Input) query() (model.Query, error) {
	q := model.Query{Mode: model.Search, Tag: in.Tags, Count: cmp.Or(in.Count, 1), Page: cmp.Or(in.Page, 1)}
	chosen := 0
	for _, value := range []string{in.Tags, in.ArtworkID, in.Ranking} {
		if value != "" {
			chosen++
		}
	}
	if chosen > 1 || q.Count < 1 || q.Page < 1 || !model.ValidTag(in.Tags) {
		return q, errcode.InvalidArgument.New("tags、artwork_id 和 ranking 只能填一项，关键词最多 48 个字符，页码和张数须为正数")
	}
	var ok bool
	switch {
	case in.ArtworkID != "":
		q.Mode, q.Count = model.Artwork, 1
		if q.PID, ok = model.ParseArtworkID(in.ArtworkID); !ok {
			return q, errcode.InvalidArgument.New("artwork_id 须为 Pixiv 作品 ID 或链接")
		}
	case in.Ranking != "":
		q.Mode = model.Ranking
		if q.Rank, ok = model.ParseRank(in.Ranking); !ok {
			return q, errcode.InvalidArgument.New("ranking 须为 day、week 或 month")
		}
	}
	return q, nil
}
