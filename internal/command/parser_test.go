package command

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/model"
)

func parse(name, raw string) (model.Query, error) {
	i := slices.IndexFunc(imageCommands, func(cmd imageCommand) bool { return cmd.name == name })
	return imageCommands[i].query(raw)
}

func TestParse(t *testing.T) {
	for _, tc := range []struct {
		cmd, raw, tag, pid, rank string
		count, page              int
	}{
		{"p", "", "", "", "", 1, 1}, {"p", "初音  白裙 3", "初音 白裙", "", "", 3, 1}, {"p", "2", "", "", "", 2, 1},
		{"pr", "周 3", "", "", "week", 3, 1}, {"pr", "MONTH", "", "", "month", 1, 1},
		{"pd", "https://www.pixiv.net/en/artworks/12345 2", "", "12345", "", 1, 2},
	} {
		q, err := parse(tc.cmd, tc.raw)
		if err != nil || q.Tag != tc.tag || q.PID != tc.pid || q.Rank != tc.rank || q.Count != tc.count || q.Page != tc.page {
			t.Errorf("%v: %+v %v", tc, q, err)
		}
	}
	for _, s := range []string{"p 0", "p -1", "p " + strings.Repeat("空", 49), "pd 1 0", "pd https://bad.invalid/artworks/12", "pd https://pixiv.net/artworks/123?extra", "pr noon", "pr 日 0", "pr 周 1 2"} {
		cmd, raw, _ := strings.Cut(s, " ")
		if _, err := parse(cmd, raw); err == nil {
			t.Error(s)
		}
	}
}

func TestCooldown(t *testing.T) {
	b := cooldown{}
	if !b.admit("a", time.Minute) || b.admit("a", time.Minute) || !b.admit("b", time.Minute) || !b.admit("a", 0) {
		t.Fatal("cooldown")
	}
}
