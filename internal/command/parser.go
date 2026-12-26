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

// imageCommands 是全部取图相关指令：
// /p 为日常万能入口，/pa、/ps、/pt 分别负责画师、关联推荐和强制按词搜索。
var imageCommands = []imageCommand{
	{
		name:        "p",
		description: "随机取图、搜图、看指定作品或榜单",
		usage:       "/p [关键词] [数量]\n示例：/p 3、/p 初音 2、/p 152606185 p2、/p 日榜 3",
		parse:       parseMain,
	},
	{
		name:        "pa",
		description: "按画师 ID、链接或作品查图，或按名字搜画师",
		usage:       "/pa <画师ID|画师链接|作品链接|画师名> [数量]\n示例：/pa 12345 3、/pa 望月けい",
		parse:       parseAuthor,
	},
	{
		name:        "ps",
		description: "按作品 ID 或链接查找关联推荐作品",
		usage:       "/ps <作品ID或链接> [数量]\n示例：/ps 152606185 3",
		parse:       parseRelated,
	},
	{
		name:        "pt",
		description: "强制按关键词搜索，跳过链接/PID/榜单识别",
		usage:       "/pt <关键词> [数量]\n示例：/pt 日榜 3",
		parse:       parseTagSearch,
	},
}

// number 匹配末尾表示数量的参数，带符号的数字也算数量，再由校验拒绝非正整数。
var number = regexp.MustCompile(`^[+-]?[0-9]+$`)

// explicitRankNames 是 /p 中无需前缀“榜”字即可直接触发榜单的明确中文词。
var explicitRankNames = map[string]string{
	"日榜":  "day",
	"周榜":  "week",
	"月榜":  "month",
	"新人榜": "week_rookie",
	"原创榜": "week_original",
	"男榜":  "day_male",
	"男性向": "day_male",
	"女榜":  "day_female",
	"女性向": "day_female",
}

const minAutoPID = 10000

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

func isAutoPID(s string) bool {
	if !regexp.MustCompile(`^[1-9][0-9]*$`).MatchString(s) {
		return false
	}
	if len(s) > 5 {
		return true
	}
	n, err := strconv.Atoi(s)
	return err == nil && n >= minAutoPID
}

func parseMain(args []string) (parsedCommand, bool) {
	q := defaultQuery()
	if len(args) == 0 {
		q.Mode = model.Search
		return parsedCommand{query: q}, true
	}
	first := args[0]

	// 1. Pixiv 作品链接或 >= 10000 的纯数字 PID。
	if pid, ok := model.ParseArtworkURL(first); ok || isAutoPID(first) {
		if !ok {
			pid = first
		}
		if len(args) > 2 {
			return parsedCommand{}, false
		}
		page := 1
		if len(args) == 2 {
			var valid bool
			page, valid = model.ParsePage(args[1])
			if !valid {
				return parsedCommand{}, false
			}
		}
		q.Mode, q.PID, q.Page = model.Artwork, pid, page
		return parsedCommand{query: q}, true
	}

	// 2. Pixiv 画师主页链接。
	if uid, ok := model.ParseUserURL(first); ok {
		q.Mode, q.AuthorID = model.Author, uid
		if !parseNumber(&q.Count, args[1:]) {
			return parsedCommand{}, false
		}
		return parsedCommand{query: q}, true
	}

	// 3. 榜单：/p 榜 [类型] [日期] [数量] 或 /p 周榜 [日期] [数量]。
	if first == "榜" {
		return parseRankingTail("day", args[1:], true)
	}
	if rank, ok := explicitRankNames[first]; ok {
		return parseRankingTail(rank, args[1:], false)
	}

	// 4. 默认：随机数量或关键词搜索。
	return parseSearchWords(args, false)
}

func parseRankingTail(defaultRank string, rest []string, allowRank bool) (parsedCommand, bool) {
	q := defaultQuery()
	q.Mode = model.Ranking
	q.Rank = defaultRank
	i := 0
	if allowRank && i < len(rest) {
		if rank, ok := model.ParseRank(rest[i]); ok {
			q.Rank = rank
			i++
		}
	}
	if i < len(rest) {
		if date, ok := model.ParseDate(rest[i]); ok {
			q.Date = date
			i++
		}
	}
	if !parseNumber(&q.Count, rest[i:]) {
		return parsedCommand{}, false
	}
	return parsedCommand{query: q}, true
}

func parseSearchWords(args []string, requireTag bool) (parsedCommand, bool) {
	q := defaultQuery()
	q.Mode = model.Search
	if n := len(args); n > 0 && number.MatchString(args[n-1]) {
		if !parseNumber(&q.Count, args[n-1:]) {
			return parsedCommand{}, false
		}
		args = args[:n-1]
	}
	q.Tag = strings.Join(args, " ")
	if requireTag && q.Tag == "" {
		return parsedCommand{}, false
	}
	if !model.ValidTag(q.Tag) {
		return parsedCommand{}, false
	}
	return parsedCommand{query: q}, true
}

func parseTagSearch(args []string) (parsedCommand, bool) {
	return parseSearchWords(args, true)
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
	// 画师名称搜索。
	word := strings.TrimSpace(strings.Join(args, " "))
	if word == "" || !model.ValidTag(word) {
		return parsedCommand{}, false
	}
	return parsedCommand{searchUser: word}, true
}

func parseRelated(args []string) (parsedCommand, bool) {
	if len(args) == 0 {
		return parsedCommand{}, false
	}
	pid, ok := model.ParseArtworkID(args[0])
	if !ok {
		return parsedCommand{}, false
	}
	q := defaultQuery()
	q.Mode, q.PID = model.Related, pid
	if !parseNumber(&q.Count, args[1:]) {
		return parsedCommand{}, false
	}
	return parsedCommand{query: q}, true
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
