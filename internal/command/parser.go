package command

import (
	"errors"
	"regexp"
	"strconv"
	"strings"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/model"
)

// parsedCommand 表示一条聊天指令解析后的意图。
// 当 searchUser 非空时，表示按画师名查询列表而非直接取图。
type parsedCommand struct {
	query      model.Query
	searchUser string
}

// imageCommand 是一条聊天指令的声明。
type imageCommand struct {
	name, description string
	usage             string // 参数有误时展示的用法和示例。
	parse             func(args []string) (parsedCommand, bool)
}

// imageCommands 登记聊天取图指令和参数用法。
var imageCommands = []imageCommand{
	{
		name:        "p",
		description: "随机取图、按关键词搜图或按画师主页取图",
		usage:       "/p [关键词或画师主页链接] [数量]\n示例：/p 3、/p 初音 2\n指定作品请用 /pd 152606185 p2",
		parse:       parseMain,
	},
	{
		name:        "pd",
		description: "按 Pixiv 作品 ID 或链接获取指定页",
		usage:       "/pd <作品ID或链接> [页码]\n示例：/pd 152606185、/pd 152606185 p2",
		parse:       parseArtwork,
	},
	{
		name:        "pa",
		description: "按画师 ID、链接或作品查图，或按名字搜画师",
		usage:       "/pa <画师ID|画师链接|作品链接|画师名> [数量]\n示例：/pa 12345 3、/pa 望月けい",
		parse:       parseAuthor,
	},
}

// number 匹配末尾表示数量的参数，带符号的数字也算数量，再由校验拒绝非正整数。
var number = regexp.MustCompile(`^[+-]?[0-9]+$`)

func (cmd imageCommand) parseRaw(raw string) (parsedCommand, error) {
	out, ok := cmd.parse(strings.Fields(raw))
	if !ok {
		return parsedCommand{}, errors.New("用法：" + cmd.usage)
	}
	if out.searchUser == "" && (out.query.Count < 1 || out.query.Page < 1) {
		return parsedCommand{}, errors.New("用法：" + cmd.usage)
	}
	return out, nil
}

func defaultQuery() model.Query {
	return model.Query{Count: 1, Page: 1}
}

func parseMain(args []string) (parsedCommand, bool) {
	q := defaultQuery()
	if len(args) == 0 {
		q.Mode = model.Search
		return parsedCommand{query: q}, true
	}
	first := args[0]

	if uid, ok := model.ParseUserURL(first); ok {
		q.Mode, q.AuthorID = model.Author, uid
		if !parseNumber(&q.Count, args[1:]) {
			return parsedCommand{}, false
		}
		return parsedCommand{query: q}, true
	}

	// 避免误将作品 ID 当作随机取图的张数。
	if strings.Contains(first, "://") || number.MatchString(first) && len(first) >= 5 {
		return parsedCommand{}, false
	}
	q.Mode = model.Search
	if n := len(args); n > 0 && number.MatchString(args[n-1]) {
		if !parseNumber(&q.Count, args[n-1:]) {
			return parsedCommand{}, false
		}
		args = args[:n-1]
	}
	q.Tag = strings.Join(args, " ")
	if !model.ValidTag(q.Tag) {
		return parsedCommand{}, false
	}
	return parsedCommand{query: q}, true
}

func parseArtwork(args []string) (parsedCommand, bool) {
	if len(args) < 1 || len(args) > 2 {
		return parsedCommand{}, false
	}
	pid, ok := model.ParseArtworkID(args[0])
	if !ok {
		return parsedCommand{}, false
	}
	q := defaultQuery()
	q.Mode, q.PID = model.Artwork, pid
	if len(args) == 2 {
		q.Page, ok = model.ParsePage(args[1])
		if !ok {
			return parsedCommand{}, false
		}
	}
	return parsedCommand{query: q}, true
}

func parseAuthor(args []string) (parsedCommand, bool) {
	if len(args) == 0 {
		return parsedCommand{}, false
	}
	first := args[0]
	q := defaultQuery()
	q.Mode = model.Author

	// 画师 ID 或主页链接。
	if uid, ok := model.ParseUserID(first); ok {
		q.AuthorID = uid
		if !parseNumber(&q.Count, args[1:]) {
			return parsedCommand{}, false
		}
		return parsedCommand{query: q}, true
	}
	// 作品链接：按原作者取其他作品。
	if pid, ok := model.ParseArtworkURL(first); ok {
		q.SeedPID = pid
		q.PreferSameArtworkPages = false
		if !parseNumber(&q.Count, args[1:]) {
			return parsedCommand{}, false
		}
		return parsedCommand{query: q}, true
	}
	if number.MatchString(first) || strings.Contains(first, "://") {
		return parsedCommand{}, false
	}
	// 画师名称搜索。
	word := strings.TrimSpace(strings.Join(args, " "))
	if word == "" || !model.ValidTag(word) {
		return parsedCommand{}, false
	}
	return parsedCommand{searchUser: word}, true
}

// parseNumber 读取末尾可以省略的数字，省略时保留 dst 原来的值。
func parseNumber(dst *int, args []string) bool {
	if len(args) == 0 {
		return true
	}
	n, err := strconv.Atoi(args[0])
	*dst = n
	return err == nil && len(args) == 1
}
