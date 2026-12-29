// Package filter 判断查询和作品是否符合分级、屏蔽词等内容规则。
package filter

import (
	"strings"

	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/model"
)

// Policy 是一次请求适用的内容规则，已合并全局和会话设置。
type Policy struct {
	Adult        bool // 允许 R18，R18G 和未知分级始终拒绝。
	Strict       bool // 屏蔽词按子串匹配，并检查标题。
	ExcludeAI    bool
	ExcludeManga bool
	Blocked      map[string]bool // 屏蔽的作品 ID。
	Terms        map[string]bool // 屏蔽词，须先经过 Fold。
}

// Fold 统一全半角和大小写并去掉首尾空白，让屏蔽词不受写法影响。
func Fold(s string) string { return strings.TrimSpace(cases.Fold().String(norm.NFKC.String(s))) }

// contains 报告 text 是否包含任一屏蔽词。
func (p Policy) contains(text string) bool {
	text = Fold(text)
	for term := range p.Terms {
		if strings.Contains(text, term) {
			return true
		}
	}
	return false
}

// Rejects 报告查询本身是否命中屏蔽规则，命中时不必请求图源。
func (p Policy) Rejects(q model.Query) bool {
	if p.Blocked[q.PID] || p.Blocked[q.SeedPID] || p.Terms[Fold(q.Tag)] {
		return true
	}
	if p.Strict {
		return p.contains(q.Tag)
	}
	for _, part := range strings.Fields(q.Tag) {
		if p.Terms[Fold(part)] {
			return true
		}
	}
	return false
}

// Allows 报告作品能否发送。信息不完整的作品和动图一律拒绝。
func (p Policy) Allows(w model.Work) bool {
	if !model.ValidID(w.PID) || p.Blocked[w.PID] || w.Page < 1 || w.URL == "" || w.Ugoira {
		return false
	}
	if w.Rating != 0 && !(p.Adult && w.Rating == 1) {
		return false
	}
	if p.ExcludeAI && w.AI || p.ExcludeManga && w.Manga {
		return false
	}
	for _, tag := range w.Tags {
		if p.Terms[Fold(tag)] {
			return false
		}
	}
	return !p.Strict || !p.contains(w.Title)
}

// AllowsUser 报告画师公开身份是否未命中屏蔽词规则。
func (p Policy) AllowsUser(u model.User) bool {
	if !model.ValidID(u.ID) {
		return false
	}
	if p.Strict {
		return !p.contains(u.Name) && !p.contains(u.Account)
	}
	for _, field := range []string{u.Name, u.Account} {
		for _, part := range strings.Fields(field) {
			if p.Terms[Fold(part)] {
				return false
			}
		}
		if folded := Fold(field); folded != "" && p.Terms[folded] {
			return false
		}
	}
	return true
}
