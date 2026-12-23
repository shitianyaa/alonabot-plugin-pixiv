package command

import (
	"errors"
	"regexp"
	"strconv"
	"strings"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/model"
)

// imageCommand 是一条取图指令。
type imageCommand struct {
	name, description string
	usage             string // 参数有误时展示的用法。
	// parse 把参数写入 q，q 的 Count 和 Page 已经设为 1。参数有误时返回 false。
	parse func(q *model.Query, args []string) bool
}

// imageCommands 是全部取图指令。新增指令时在这里加一项，冷却、收费和发送由取图流程统一处理。
var imageCommands = []imageCommand{
	{"p", "随机取图或按关键词搜索，可在末尾指定数量", "/p [关键词，最多 48 字符] [数量]", parseSearch},
	{"pd", "按 Pixiv 作品 ID 或链接取指定页", "/pd <作品 ID 或标准链接> [页码]", parseArtwork},
	{"pr", "按日、周或月榜顺序取图", "/pr <日|周|月> [数量]", parseRanking},
}

// number 匹配末尾表示数量的参数，带符号的数字也算数量，再由 query 拒绝负数。
var number = regexp.MustCompile(`^[+-]?[0-9]+$`)

// query 解析用户输入，参数有误时返回带用法说明的错误。
func (cmd imageCommand) query(raw string) (model.Query, error) {
	q := model.Query{Count: 1, Page: 1}
	if !cmd.parse(&q, strings.Fields(raw)) || q.Count < 1 || q.Page < 1 {
		return q, errors.New("用法：" + cmd.usage)
	}
	return q, nil
}

func parseSearch(q *model.Query, args []string) bool {
	q.Mode = model.Search
	ok := true
	if n := len(args); n > 0 && number.MatchString(args[n-1]) {
		ok = parseNumber(&q.Count, args[n-1:])
		args = args[:n-1]
	}
	q.Tag = strings.Join(args, " ")
	return ok && model.ValidTag(q.Tag)
}

func parseArtwork(q *model.Query, args []string) (ok bool) {
	q.Mode = model.Artwork
	if len(args) == 0 {
		return false
	}
	q.PID, ok = model.ParseArtworkID(args[0])
	return ok && parseNumber(&q.Page, args[1:])
}

func parseRanking(q *model.Query, args []string) (ok bool) {
	q.Mode = model.Ranking
	if len(args) == 0 {
		return false
	}
	q.Rank, ok = model.ParseRank(args[0])
	return ok && parseNumber(&q.Count, args[1:])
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
