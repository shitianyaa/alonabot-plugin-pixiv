package lolicon

import (
	"net/http"
	"strings"
	"testing"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/model"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/provider"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/testutil"
)

func TestSearchParameters(t *testing.T) {
	for _, tc := range []struct {
		quality, size, r18 string
		adult              bool
	}{
		{"original", "original", "0", false}, {"large", "regular", "2", true}, {"medium", "small", "0", false},
	} {
		t.Run(tc.quality, func(t *testing.T) {
			c := Client{HTTP: &http.Client{Transport: testutil.Transport(func(r *http.Request) *http.Response {
				v := r.URL.Query()
				if r.URL.Host != "api.lolicon.app" || strings.Join(v["tag"], ",") != "初音,白裙" || v.Get("r18") != tc.r18 || v.Get("size") != tc.size || v.Get("excludeAI") != "true" {
					t.Fatal(v)
				}
				urls := `"` + tc.size + `":"image"`
				if tc.size != "regular" {
					urls += `,"regular":"reg"`
				}
				return testutil.Response(200, `{"data":[{"pid":2,"p":1,"urls":{`+urls+`}}]}`)
			})}}
			q := model.Query{Tag: "初音 白裙", Quality: tc.quality, Adult: tc.adult, ExcludeAI: true}
			b, err := c.Fetch(t.Context(), q, "")
			if err != nil || len(b.Works) != 1 {
				t.Fatal(err, b)
			}
			w := b.Works[0]
			wantFallback := ""
			if tc.quality == "original" {
				wantFallback = "reg"
			}
			if w.Page != 2 || w.PID != "2" || w.URL != "image" || w.FallbackURL != wantFallback || w.Rating != -1 {
				t.Fatal(w)
			}
			q.Tag = "a b c d"
			if _, err = c.Fetch(t.Context(), q, ""); err != provider.ErrAPI {
				t.Fatal(err)
			}
		})
	}
}
