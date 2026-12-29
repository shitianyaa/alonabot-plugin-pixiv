package agent

import (
	"cmp"
	"reflect"
	"strings"

	"github.com/AlonaBot/AlonaBot/sdk"
	"github.com/AlonaBot/AlonaBot/sdk/errcode"
	"github.com/AlonaBot/AlonaBot/sdk/permission/caller"
	"github.com/AlonaBot/AlonaBot/sdk/tool"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/gallery"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/model"
)

const (
	artworksDescription = "只读查询公开作品候选、单件详情（使用 artwork_id，不支持 targets）或本会话最近一次发图摘要（mode=recent），不发图、不占去重。" +
		"用户要求挑热门图时传 include_stats=true 补查收藏/浏览（未知为 null，不当 0）；" +
		"用户追问刚才那张图的画师或要同作者/同类型图时先查 mode=recent。"
	usersDescription   = "只读按名称搜索 Pixiv 画师或按 ID 查询公开身份，不发图。同名结果交由用户确认。"
	contextDescription = "只读查看当前会话生效的取图上限、画质、安全开关及可用图源与模式。"
)

// ArtworksInput 是 get_pixiv_artworks 的参数。
type ArtworksInput struct {
	QueryInput
	Limit        int    `json:"limit,omitempty" jsonschema:"最多返回的候选数量，默认 5，范围 1 至 20"`
	IncludeStats bool   `json:"include_stats,omitempty" jsonschema:"是否补查收藏和浏览数，默认 false"`
	Cursor       string `json:"cursor,omitempty" jsonschema:"续查游标，传入时只需传 cursor"`
}

// ArtworkRecord 是只读查询返回的单张作品元数据。
type ArtworkRecord struct {
	PID      string       `json:"pid"`
	Title    string       `json:"title"`
	Author   string       `json:"author"`
	AuthorID string       `json:"author_id,omitempty"`
	Page     int          `json:"page,omitempty"`
	Pages    int          `json:"pages,omitempty"`
	Width    int          `json:"width,omitempty"`
	Height   int          `json:"height,omitempty"`
	Tags     []string     `json:"tags,omitempty"`
	URL      string       `json:"url"`
	Stats    *model.Stats `json:"stats,omitempty"`
}

// ArtworksOutput 是 get_pixiv_artworks 的结果。
type ArtworksOutput struct {
	Source     string          `json:"source,omitempty"`
	Records    []ArtworkRecord `json:"records"`
	NextCursor string          `json:"next_cursor,omitempty"`
	Sampled    bool            `json:"sampled,omitempty"`
}

// UsersInput 是 get_pixiv_users 的参数。
type UsersInput struct {
	Word   string `json:"word,omitempty" jsonschema:"画师名称关键词，与 user_id 二选一"`
	UserID string `json:"user_id,omitempty" jsonschema:"Pixiv 画师 ID 或链接，与 word 二选一"`
	Limit  int    `json:"limit,omitempty" jsonschema:"最多返回的画师数，默认 5，范围 1 至 20"`
	Cursor string `json:"cursor,omitempty" jsonschema:"续查时只传 cursor"`
}

// UsersOutput 是 get_pixiv_users 的结果。
type UsersOutput struct {
	Users      []model.User `json:"users"`
	NextCursor string       `json:"next_cursor,omitempty"`
}

// ContextInput 是 get_pixiv_context 的空参数结构。
type ContextInput struct{}

func registerReadTools(p *sdk.Plugin, g *gallery.Gallery) {
	p.Tool("get_pixiv_artworks").Description(artworksDescription).Effect(tool.ReadOnly).Permission(caller.Any).
		Handle(func(c *sdk.ToolContext, in ArtworksInput) (ArtworksOutput, error) {
			out := ArtworksOutput{Records: []ArtworkRecord{}}
			var q model.Query
			var isRecent bool
			var err error
			if in.Cursor != "" && (!reflect.ValueOf(in.QueryInput).IsZero() || in.IncludeStats || in.Limit != 0) {
				return out, errcode.InvalidArgument.New("续查时只传 cursor")
			}
			if in.Cursor == "" {
				q, isRecent, err = in.QueryInput.parseRead()
				if err != nil {
					return out, err
				}
			}
			limit := cmp.Or(in.Limit, 5)
			if limit < 1 || limit > 20 {
				return out, errcode.InvalidArgument.New("limit 须在 1 至 20 之间")
			}
			var page gallery.ArtworkPage
			if isRecent {
				page, err = g.RecentArtworksPage(c, limit, in.IncludeStats)
			} else {
				page, err = g.SearchArtworks(c, q, limit, in.Cursor, in.IncludeStats)
			}
			if err != nil {
				if c.Err() != nil {
					return out, c.Err()
				}
				return out, errcode.FailedPrecondition.New(err.Error())
			}
			out.Source, out.NextCursor, out.Sampled = page.Source, page.NextCursor, page.Sampled
			for _, w := range page.Records {
				out.Records = append(out.Records, ArtworkRecord{
					PID:      w.PID,
					Title:    w.Title,
					Author:   w.Author,
					AuthorID: w.AuthorID,
					Page:     w.Page,
					Pages:    w.Pages,
					Width:    w.Width,
					Height:   w.Height,
					Tags:     w.Tags,
					URL:      "https://www.pixiv.net/artworks/" + w.PID,
					Stats:    w.Stats,
				})
			}
			return out, nil
		})

	p.Tool("get_pixiv_users").Description(usersDescription).Effect(tool.ReadOnly).Permission(caller.Any).
		Handle(func(c *sdk.ToolContext, in UsersInput) (UsersOutput, error) {
			out := UsersOutput{Users: []model.User{}}
			in.Word = strings.TrimSpace(in.Word)
			if in.Cursor != "" && (in.Word != "" || in.UserID != "" || in.Limit != 0) {
				return out, errcode.InvalidArgument.New("续查时只传 cursor")
			}
			if !model.ValidTag(in.Word) {
				return out, errcode.InvalidArgument.New("画师名最多 48 个字符")
			}
			if (in.Word != "") == (in.UserID != "") && in.Cursor == "" {
				return out, errcode.InvalidArgument.New("word 与 user_id 须二选一")
			}
			limit := cmp.Or(in.Limit, 5)
			if limit < 1 || limit > 20 {
				return out, errcode.InvalidArgument.New("limit 须在 1 至 20 之间")
			}
			if in.UserID != "" {
				uid, ok := model.ParseUserID(in.UserID)
				if !ok {
					return out, errcode.InvalidArgument.New("user_id 须为正整数或画师主页链接")
				}
				user, err := g.GetUser(c, uid)
				if err != nil {
					if c.Err() != nil {
						return out, c.Err()
					}
					return out, errcode.FailedPrecondition.New(err.Error())
				}
				out.Users = []model.User{user}
				return out, nil
			}
			users, next, err := g.SearchUsers(c, in.Word, in.Cursor, limit)
			if err != nil {
				if c.Err() != nil {
					return out, c.Err()
				}
				return out, errcode.FailedPrecondition.New(err.Error())
			}
			if users != nil {
				out.Users = users
			}
			out.NextCursor = next
			return out, nil
		})

	p.Tool("get_pixiv_context").Description(contextDescription).Effect(tool.ReadOnly).Permission(caller.Any).
		Handle(func(c *sdk.ToolContext, _ ContextInput) (gallery.SessionContext, error) {
			info, err := g.ContextInfo(c)
			if err != nil {
				if c.Err() != nil {
					return gallery.SessionContext{}, c.Err()
				}
				return gallery.SessionContext{}, errcode.FailedPrecondition.New(err.Error())
			}
			return info, nil
		})
}
