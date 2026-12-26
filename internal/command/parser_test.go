package command

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/model"
)

func parse(name, raw string) (parsedCommand, error) {
	i := slices.IndexFunc(imageCommands, func(cmd imageCommand) bool { return cmd.name == name })
	return imageCommands[i].parseRaw(raw)
}

func TestParse(t *testing.T) {
	for _, tc := range []struct {
		cmd, raw            string
		mode                model.Mode
		tag, pid, uid, rank string
		date, searchUser    string
		count, page         int
	}{
		{"p", "", model.Search, "", "", "", "", "", "", 1, 1},
		{"p", "初音  白裙 3", model.Search, "初音 白裙", "", "", "", "", "", 3, 1},
		{"p", "2", model.Search, "", "", "", "", "", "", 2, 1},
		{"p", "152606185", model.Artwork, "", "152606185", "", "", "", "", 1, 1},
		{"p", "152606185 p2", model.Artwork, "", "152606185", "", "", "", "", 1, 2},
		{"p", "https://www.pixiv.net/en/artworks/12345?utm_source=share#top 第3页", model.Artwork, "", "12345", "", "", "", "", 1, 3},
		{"p", "https://www.pixiv.net/users/7788 3", model.Author, "", "", "7788", "", "", "", 3, 1},
		{"p", "榜", model.Ranking, "", "", "", "day", "", "", 1, 1},
		{"p", "榜 原创 2026-01-01 3", model.Ranking, "", "", "", "week_original", "2026-01-01", "", 3, 1},
		{"p", "周榜 3", model.Ranking, "", "", "", "week", "", "", 3, 1},
		{"pa", "12345 3", model.Author, "", "", "12345", "", "", "", 3, 1},
		{"pa", "https://www.pixiv.net/users/12345 2", model.Author, "", "", "12345", "", "", "", 2, 1},
		{"pa", "https://www.pixiv.net/artworks/99999 4", model.Author, "", "", "", "", "", "", 4, 1},
		{"pa", "望月けい", "", "", "", "", "", "", "望月けい", 0, 0},
		{"ps", "https://pixiv.net/artworks/152606185?a=1 2", model.Related, "", "152606185", "", "", "", "", 2, 1},
		{"pt", "日榜 3", model.Search, "日榜", "", "", "", "", "", 3, 1},
	} {
		got, err := parse(tc.cmd, tc.raw)
		if err != nil {
			t.Errorf("%s %q unexpected error: %v", tc.cmd, tc.raw, err)
			continue
		}
		if tc.searchUser != "" {
			if got.searchUser != tc.searchUser {
				t.Errorf("%s %q got user %q, want %q", tc.cmd, tc.raw, got.searchUser, tc.searchUser)
			}
			continue
		}
		q := got.query
		if q.Mode != tc.mode || q.Tag != tc.tag || q.PID != tc.pid || q.AuthorID != tc.uid || q.Rank != tc.rank || q.Date != tc.date || q.Count != tc.count || q.Page != tc.page {
			t.Errorf("%s %q: got %+v, want %+v", tc.cmd, tc.raw, q, tc)
		}
	}
	for _, s := range []string{
		"p 0", "p -1", "p " + strings.Repeat("空", 49),
		"p 152606185 0", "p 152606185 2 3",
		"p 榜 2026-01-01 0", "p 周榜 1 2",
		"pa ", "pa 12345 0", "pa 12345 1 2",
		"ps ", "ps not-an-id", "ps 12345 0",
		"pt ", "pt 3",
	} {
		cmd, raw, _ := strings.Cut(s, " ")
		if _, err := parse(cmd, raw); err == nil {
			t.Errorf("expected error for %q", s)
		}
	}
}

func TestCooldown(t *testing.T) {
	b := cooldown{}
	if !b.admit("a", time.Minute) || b.admit("a", time.Minute) || !b.admit("b", time.Minute) || !b.admit("a", 0) {
		t.Fatal("cooldown")
	}
}
