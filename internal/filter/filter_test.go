package filter

import (
	"testing"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/model"
)

func TestFiltering(t *testing.T) {
	p := Policy{Terms: map[string]bool{"abc": true}, Blocked: map[string]bool{"42": true}}
	if !p.Rejects(model.Query{Tag: "ＡＢＣ test"}) || !p.Rejects(model.Query{PID: "42"}) || !p.Rejects(model.Query{SeedPID: "42"}) {
		t.Fatal("precheck")
	}
	w := model.Work{PID: "1", Page: 1, URL: "test"}
	w.Tags = []string{"OK", "AbC"}
	if p.Allows(w) {
		t.Fatal("translated tag")
	}
	w.Tags = nil
	w.Title = "abcdef"
	if !p.Allows(w) {
		t.Fatal("loose mode")
	}
	p.Strict = true
	if p.Allows(w) {
		t.Fatal("Strict title")
	}
	w.Title = "clean"
	p.ExcludeAI, p.ExcludeManga = true, true
	if !p.Allows(w) || p.Allows(model.Work{PID: "1", Page: 1, URL: "test", AI: true}) || p.Allows(model.Work{PID: "1", Page: 1, URL: "test", Manga: true}) || p.Allows(model.Work{PID: "1", Page: 1, URL: "test", Ugoira: true}) {
		t.Fatal("AI, manga or ugoira")
	}
	if p.AllowsUser(model.User{ID: "9", Name: "abcdef", Account: "ok"}) || !p.AllowsUser(model.User{ID: "9", Name: "clean", Account: "artist"}) {
		t.Fatal("user filter")
	}
	for _, rating := range []int{-1, 1, 2, 99} {
		w.Rating = rating
		if p.Allows(w) {
			t.Error("rating", rating)
		}
		p.Adult = true
		if p.Allows(w) != (rating == 1) {
			t.Error("mixed rating", rating)
		}
		p.Adult = false
	}
}
