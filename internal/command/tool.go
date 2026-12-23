package command

import (
	"cmp"
	"unicode/utf8"

	"github.com/AlonaBot/AlonaBot/sdk"
	"github.com/AlonaBot/AlonaBot/sdk/errcode"
	"github.com/AlonaBot/AlonaBot/sdk/tool"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/model"
)

const toolDescription = "Find Pixiv illustrations and send them to the current chat. Call it only when the user explicitly asks for an image, because the user may be charged for every image sent. " +
	"Use tags for a search, artwork_id for one specific artwork, or ranking for a chart; leave all three empty for random images. " +
	"The images are already in the chat when the call returns. Do not send them again, and do not call again when fewer images arrive than requested."

// ToolInput selects images by tags, artwork or ranking.
type ToolInput struct {
	Tags      string `json:"tags,omitempty" jsonschema:"Space separated tags that must all match, at most 48 characters"`
	ArtworkID string `json:"artwork_id,omitempty" jsonschema:"Pixiv artwork ID or link"`
	Page      int    `json:"page,omitempty" jsonschema:"Page of the artwork, starting at 1"`
	Ranking   string `json:"ranking,omitempty" jsonschema:"Pixiv chart: day, week or month"`
	Count     int    `json:"count,omitempty" jsonschema:"Number of images, 1 by default"`
}

// ToolArtwork describes an image confirmed as sent.
type ToolArtwork struct {
	PID    string `json:"pid"`
	Title  string `json:"title"`
	Author string `json:"author"`
}

// ToolOutput reports what was sent and what the user paid.
type ToolOutput struct {
	Sent     []ToolArtwork `json:"sent"`
	Charged  int64         `json:"charged"`
	Balance  int64         `json:"balance,omitempty"`
	Currency string        `json:"currency,omitempty"`
}

func (b *Handler) registerTool(p *sdk.Plugin) {
	p.Tool("get_pixiv_image").Description(toolDescription).Effect(tool.Write).Access(tool.AccessPublic).
		Handle(func(c *sdk.ToolContext, in ToolInput) (ToolOutput, error) {
			out := ToolOutput{Sent: []ToolArtwork{}}
			q, err := in.query()
			if err != nil {
				return out, err
			}
			if c.Session() == "" {
				return out, errcode.NoDefaultTarget.New("there is no chat to send images to")
			}
			works, receipt, err := b.fetch(c, q)
			if err != nil {
				if c.Err() != nil {
					return out, c.Err()
				}
				return out, errcode.FailedPrecondition.New(err.Error())
			}
			for _, w := range works {
				out.Sent = append(out.Sent, ToolArtwork{PID: w.PID, Title: w.Title, Author: w.Author})
			}
			out.Charged, out.Balance, out.Currency = receipt.Amount, receipt.Balance, receipt.Currency
			return out, nil
		})
}

func (in ToolInput) query() (model.Query, error) {
	q := model.Query{Command: "p", Tag: in.Tags, Count: cmp.Or(in.Count, 1), Page: cmp.Or(in.Page, 1)}
	modes := 0
	for _, value := range []string{in.Tags, in.ArtworkID, in.Ranking} {
		if value != "" {
			modes++
		}
	}
	if modes > 1 || q.Count < 1 || q.Page < 1 || utf8.RuneCountInString(in.Tags) > maxTagLength {
		return q, errcode.InvalidArgument.New("use only one of tags, artwork_id and ranking, with positive numbers")
	}
	switch {
	case in.ArtworkID != "":
		m := artworkID.FindStringSubmatch(in.ArtworkID)
		if m == nil {
			return q, errcode.InvalidArgument.New("artwork_id must be a Pixiv artwork ID or link")
		}
		q.Command, q.PID, q.Count = "pd", m[1]+m[2], 1
	case in.Ranking != "":
		q.Command, q.Rank = "pr", ranks[in.Ranking]
		if q.Rank == "" {
			return q, errcode.InvalidArgument.New("ranking must be day, week or month")
		}
	}
	return q, nil
}
