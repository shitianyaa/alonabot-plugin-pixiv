package filter

import (
	"strings"

	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/model"
)

type Policy struct {
	Adult, Strict, ExcludeAI, ExcludeManga bool
	Blocked                                map[string]bool
	Terms                                  map[string]bool
}

func Fold(s string) string { return strings.TrimSpace(cases.Fold().String(norm.NFKC.String(s))) }

func (p Policy) contains(text string) bool {
	text = Fold(text)
	for term := range p.Terms {
		if strings.Contains(text, term) {
			return true
		}
	}
	return false
}

func (p Policy) Rejects(q model.Query) bool {
	if p.Blocked[q.PID] || p.Terms[Fold(q.Tag)] {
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

func (p Policy) Allows(w model.Work) bool {
	if w.PID == "" || w.PID[0] < '1' || w.PID[0] > '9' || p.Blocked[w.PID] || w.Page < 1 || w.URL == "" {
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
