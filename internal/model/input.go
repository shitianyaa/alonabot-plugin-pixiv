package model

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// maxTagLength 是一次搜索的关键词合计长度上限。
const maxTagLength = 48

var (
	positiveDigits = regexp.MustCompile(`^[1-9][0-9]{0,19}$`)
	artworkURLPath = regexp.MustCompile(`^/(?:[a-z]{2}/)?artworks/([1-9][0-9]{0,19})/?$`)
	userURLPath    = regexp.MustCompile(`^/(?:[a-z]{2}/)?users/([1-9][0-9]{0,19})/?$`)
	pagePattern    = regexp.MustCompile(`^(?:[pP]([1-9][0-9]*)|([1-9][0-9]*)[pP]|第([1-9][0-9]*)页|([1-9][0-9]*))$`)
	datePattern    = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	ranks          = map[string]string{
		"日":             "day",
		"日榜":            "day",
		"day":           "day",
		"周":             "week",
		"周榜":            "week",
		"week":          "week",
		"月":             "month",
		"月榜":            "month",
		"month":         "month",
		"新人":            "week_rookie",
		"新人榜":           "week_rookie",
		"rookie":        "week_rookie",
		"week_rookie":   "week_rookie",
		"原创":            "week_original",
		"原创榜":           "week_original",
		"original":      "week_original",
		"week_original": "week_original",
		"男":             "day_male",
		"男性向":           "day_male",
		"男榜":            "day_male",
		"male":          "day_male",
		"day_male":      "day_male",
		"女":             "day_female",
		"女性向":           "day_female",
		"女榜":            "day_female",
		"female":        "day_female",
		"day_female":    "day_female",
	}
)

func parsePixivPathID(text string, pathPattern *regexp.Regexp) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(text))
	if err != nil || u.Scheme != "https" || u.User != nil {
		return "", false
	}
	if host := strings.ToLower(u.Host); host != "www.pixiv.net" && host != "pixiv.net" {
		return "", false
	}
	m := pathPattern.FindStringSubmatch(u.Path)
	if m == nil {
		return "", false
	}
	return m[1], true
}

// ValidID 检查作品或画师的纯数字 ID，不接受前导零和链接。
func ValidID(id string) bool { return positiveDigits.MatchString(id) }

// ParseArtworkURL 从标准 Pixiv 作品链接中提取正整数 ID，忽略查询参数和片段。
func ParseArtworkURL(text string) (id string, ok bool) {
	return parsePixivPathID(text, artworkURLPath)
}

// ParseArtworkID 从正整数作品 ID 或标准作品链接中取出 ID，链接忽略查询参数和片段。
func ParseArtworkID(text string) (id string, ok bool) {
	trimmed := strings.TrimSpace(text)
	if ValidID(trimmed) {
		return trimmed, true
	}
	return ParseArtworkURL(trimmed)
}

// ParseUserURL 从标准 Pixiv 画师主页链接中提取正整数 ID，忽略查询参数和片段。
func ParseUserURL(text string) (id string, ok bool) {
	return parsePixivPathID(text, userURLPath)
}

// ParseUserID 从正整数画师 ID 或标准画师主页链接中取出 ID。
func ParseUserID(text string) (id string, ok bool) {
	trimmed := strings.TrimSpace(text)
	if ValidID(trimmed) {
		return trimmed, true
	}
	return ParseUserURL(trimmed)
}

// ParsePage 解析作品页码，支持 2、p2、P2、2p、2P、第2页。
func ParsePage(text string) (int, bool) {
	m := pagePattern.FindStringSubmatch(strings.TrimSpace(text))
	if m == nil {
		return 0, false
	}
	raw := m[1] + m[2] + m[3] + m[4]
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 {
		return 0, false
	}
	return n, true
}

// ParseDate 校验 YYYY-MM-DD 格式且为有效公历日期。
func ParseDate(text string) (string, bool) {
	trimmed := strings.TrimSpace(text)
	if !datePattern.MatchString(trimmed) {
		return "", false
	}
	if _, err := time.Parse("2006-01-02", trimmed); err != nil {
		return "", false
	}
	return trimmed, true
}

// ParseRank 识别中文或英文的榜单名称，返回 Query.Rank 使用的值。
func ParseRank(text string) (rank string, ok bool) {
	rank, ok = ranks[strings.ToLower(strings.TrimSpace(text))]
	return rank, ok
}

// ValidTag 报告关键词是否在长度上限内。
func ValidTag(tag string) bool { return utf8.RuneCountInString(tag) <= maxTagLength }
