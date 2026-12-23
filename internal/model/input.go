package model

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// maxTagLength 是一次搜索的关键词合计长度上限。
const maxTagLength = 48

var (
	artworkID = regexp.MustCompile(`^(?:https://(?:www\.)?pixiv\.net/(?:[a-z]{2}/)?artworks/([1-9][0-9]{0,19})/?|([1-9][0-9]{0,19}))$`)
	ranks     = map[string]string{"日": "day", "周": "week", "月": "month", "day": "day", "week": "week", "month": "month"}
)

// ParseArtworkID 从作品 ID 或标准作品链接中取出 ID，不接受带查询参数的链接。
func ParseArtworkID(text string) (id string, ok bool) {
	m := artworkID.FindStringSubmatch(text)
	if m == nil {
		return "", false
	}
	return m[1] + m[2], true
}

// ParseRank 识别中文或英文的榜单名称，返回 Query.Rank 使用的值。
func ParseRank(text string) (rank string, ok bool) {
	rank, ok = ranks[strings.ToLower(text)]
	return rank, ok
}

// ValidTag 报告关键词是否在长度上限内。
func ValidTag(tag string) bool { return utf8.RuneCountInString(tag) <= maxTagLength }
