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
				if tc.quality == "original" && strings.Join(v["size"], ",") != "original,regular" {
					t.Fatal("missing fallback size")
				}
				urls := `"` + tc.size + `":"image"`
				if tc.size != "regular" {
					urls += `,"regular":"reg"`
				}
				items := `{"pid":2,"p":1,"urls":{` + urls + `}}`
				if tc.quality == "original" {
					items += `,{"pid":3,"p":0,"urls":{"regular":"reg-only"}}`
				}
				return testutil.Response(200, `{"data":[`+items+`]}`)
			})}}
			q := model.Query{Tag: "初音 白裙", Quality: tc.quality, Adult: tc.adult, ExcludeAI: true}
			b, err := c.Fetch(t.Context(), q, "")
			wantLen := 1
			if tc.quality == "original" {
				wantLen = 2
			}
			if err != nil || len(b.Works) != wantLen {
				t.Fatal(err, b)
			}
			w := b.Works[0]
			wantFallback := ""
			if tc.quality == "original" {
				wantFallback = "reg"
				if b.Works[1].URL != "reg-only" || b.Works[1].FallbackURL != "" {
					t.Fatalf("missing original fallback: %+v", b.Works[1])
				}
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
