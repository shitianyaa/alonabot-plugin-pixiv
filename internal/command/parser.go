package command

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/model"
)

const maxTagLength = 48

var (
	artworkID = regexp.MustCompile(`^(?:https://(?:www\.)?pixiv\.net/(?:[a-z]{2}/)?artworks/([1-9][0-9]{0,19})/?|([1-9][0-9]{0,19}))$`)
	number    = regexp.MustCompile(`^[+-]?[0-9]+$`)
	ranks     = map[string]string{"日": "day", "周": "week", "月": "month", "day": "day", "week": "week", "month": "month"}
)

func parse(command, raw string) (model.Query, error) {
	q := model.Query{Command: command, Count: 1, Page: 1}
	a := strings.Fields(raw)
	usage := map[string]string{"p": "/p [关键词，最多 48 字符] [数量]", "pd": "/pd <作品 ID 或标准链接> [页码]", "pr": "/pr <日|周|月> [数量]"}
	bad := errors.New("用法：" + usage[command])
	var err error
	switch command {
	case "p":
		if n := len(a); n > 0 && number.MatchString(a[n-1]) {
			q.Count, err = strconv.Atoi(a[n-1])
			a = a[:n-1]
		}
		q.Tag = strings.Join(a, " ")
		if utf8.RuneCountInString(q.Tag) > maxTagLength {
			return q, bad
		}
	case "pd", "pr":
		if len(a) < 1 || len(a) > 2 {
			return q, bad
		}
		if command == "pd" {
			m := artworkID.FindStringSubmatch(a[0])
			if m == nil {
				return q, bad
			}
			q.PID = m[1] + m[2]
			if len(a) == 2 {
				q.Page, err = strconv.Atoi(a[1])
			}
		} else {
			q.Rank = ranks[strings.ToLower(a[0])]
			if q.Rank == "" {
				return q, bad
			}
			if len(a) == 2 {
				q.Count, err = strconv.Atoi(a[1])
			}
		}
	default:
		return q, bad
	}
	if err != nil || q.Count < 1 || q.Page < 1 {
		return q, bad
	}
	return q, nil
}
