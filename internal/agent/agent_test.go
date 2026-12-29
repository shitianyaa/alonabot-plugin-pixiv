package agent

import (
	"testing"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/model"
)

func TestInputParse(t *testing.T) {
	in := Input{
		QueryInput: QueryInput{
			Mode: "artwork",
			Targets: []TargetInput{
				{Artwork: "https://www.pixiv.net/artworks/12345?utm=1", Page: 2},
				{Artwork: "12345", Page: 2},
				{Artwork: "67890"},
			},
			Orientation: "portrait",
			AspectRatio: 0.75,
		},
		SendMode: "forward",
	}
	q, targets, opts, err := in.parse()
	if err != nil || q.Mode != model.Artwork || len(targets) != 2 || q.Count != 2 || opts.SendMode != "forward" || !q.Selection.Active() {
		t.Fatalf("unexpected parse result: q=%+v targets=%+v opts=%+v err=%v", q, targets, opts, err)
	}
	if _, _, err := in.QueryInput.parseRead(); err == nil {
		t.Fatal("read tool ignored targets")
	}
	if q, isRecent, err := (QueryInput{Tags: " sky ", Sort: "date_asc"}).parseRead(); err != nil || isRecent || q.Sort != "date_asc" || q.Tag != "sky" {
		t.Fatal("lost search options", err)
	}
	// recent 仅允许只读查询。
	if _, _, _, err := (Input{QueryInput: QueryInput{Mode: "recent"}}).parse(); err == nil {
		t.Fatal("expected error for mode=recent on image send tool")
	}
	if _, isRecent, err := (QueryInput{Mode: "recent"}).parseRead(); err != nil || !isRecent {
		t.Fatalf("expected recent allowed on read tool: recent=%v err=%v", isRecent, err)
	}
	// 参数冲突或 count 不匹配。
	for _, bad := range []Input{
		{QueryInput: QueryInput{Tags: "a", Ranking: "day"}},
		{QueryInput: QueryInput{Mode: "search"}},
		{QueryInput: QueryInput{Mode: "artwork", Targets: []TargetInput{{Artwork: "123"}, {Artwork: "456"}}}, Count: 1},
		{SendMode: "invalid"},
		{MaxSizeMiB: -1}, {MaxSizeMiB: 1 << 43},
		{QueryInput: QueryInput{Mode: "auto", ArtworkID: "1"}},
		{QueryInput: QueryInput{Mode: "search", Tags: "   "}},
		{QueryInput: QueryInput{Mode: "author", UserID: "2", SeedPage: 2}},
		{QueryInput: QueryInput{Mode: "ranking", Page: 2}},
		{QueryInput: QueryInput{Mode: "artwork", ArtworkID: "1", Targets: in.Targets}},
		{QueryInput: QueryInput{Mode: "related", IllustID: "2", ArtworkID: "1"}},
		{QueryInput: QueryInput{Mode: "search", Tags: "sky", StartDate: "2026-01-01", EndDate: "2025-12-31"}},
	} {
		if _, _, _, err := bad.parse(); err == nil {
			t.Errorf("expected error for %+v", bad)
		}
	}
}
