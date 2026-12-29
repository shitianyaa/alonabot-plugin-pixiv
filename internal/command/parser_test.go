package command

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/model"
)

func parse(name, raw string) (parsedCommand, error) {
	for _, cmd := range imageCommands {
		if cmd.name == name {
			return cmd.parseRaw(raw)
		}
	}
	return parsedCommand{}, fmt.Errorf("unknown command %q", name)
}

func TestParse(t *testing.T) {
	for _, tc := range []struct {
		cmd, raw                        string
		mode                            model.Mode
		tag, pid, uid, seed, searchUser string
		count, page                     int
	}{
		{"p", "", model.Search, "", "", "", "", "", 1, 1},
		{"p", "初音  白裙 3", model.Search, "初音 白裙", "", "", "", "", 3, 1},
		{"p", "2", model.Search, "", "", "", "", "", 2, 1},
		{"p", "9999", model.Search, "", "", "", "", "", 9999, 1},
		{"p", "周榜 3", model.Search, "周榜", "", "", "", "", 3, 1},
		{"p", "https://www.pixiv.net/users/7788 3", model.Author, "", "", "7788", "", "", 3, 1},
		{"pd", "42", model.Artwork, "", "42", "", "", "", 1, 1},
		{"pd", "42 2", model.Artwork, "", "42", "", "", "", 1, 2},
		{"pd", "10000 2p", model.Artwork, "", "10000", "", "", "", 1, 2},
		{"pd", "152606185 p2", model.Artwork, "", "152606185", "", "", "", 1, 2},
		{"pd", "https://www.pixiv.net/en/artworks/12345?utm_source=share#top 第3页", model.Artwork, "", "12345", "", "", "", 1, 3},
		{"pa", "12345 3", model.Author, "", "", "12345", "", "", 3, 1},
		{"pa", "https://www.pixiv.net/users/12345 2", model.Author, "", "", "12345", "", "", 2, 1},
		{"pa", "https://www.pixiv.net/artworks/99999 4", model.Author, "", "", "", "99999", "", 4, 1},
		{"pa", "望月けい", "", "", "", "", "", "望月けい", 0, 0},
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
		if q.Mode != tc.mode || q.Tag != tc.tag || q.PID != tc.pid || q.AuthorID != tc.uid || q.SeedPID != tc.seed || q.Count != tc.count || q.Page != tc.page {
			t.Errorf("%s %q: got %+v, want %+v", tc.cmd, tc.raw, q, tc)
		}
	}
	for _, s := range []string{
		"p " + strings.Repeat("9", 21), "p https://pixiv.net/artworks/0", "pa 0", "pa -1", "pa https://pixiv.net/users/0",
		"p 0", "p -1", "p " + strings.Repeat("空", 49),
		"p 152606185", "p 152606185 p2", "p https://pixiv.net/artworks/42",
		"pd", "pd 0", "pd -1", "pd 0042", "pd https://pixiv.net/users/12345",
		"pd 42 0", "pd 42 p0", "pd 42 2 3", "pd 42 p" + strings.Repeat("9", 21),
		"pa ", "pa 12345 0", "pa 12345 1 2",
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
