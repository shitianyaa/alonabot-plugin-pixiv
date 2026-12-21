package service

import (
	"context"
	"iter"
	"math/rand/v2"
	"time"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/model"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/provider"
)

const maxBatches = 3

func shuffle(id provider.ID, q model.Query, works []model.Work) {
	if id == provider.Pixiv && q.Command == "p" {
		rand.Shuffle(len(works), func(i, j int) { works[i], works[j] = works[j], works[i] })
	}
}

// candidates stays on the first selected source. Stop fetching when the caller has enough.
func candidates(ctx context.Context, src source, q model.Query, b model.Batch, timeout time.Duration) iter.Seq[model.Work] {
	return func(yield func(model.Work) bool) {
		pages := 1
		cursors := map[string]bool{}
		next := func(cursor string) (model.Batch, bool) {
			if pages >= maxBatches || ctx.Err() != nil || q.Command == "pd" {
				return model.Batch{}, false
			}
			if src.id == provider.Pixiv {
				if cursor == "" || cursors[cursor] {
					return model.Batch{}, false
				}
				cursors[cursor] = true
			}
			pages++
			more, e := fetch(ctx, src, q, cursor, timeout)
			return more, e == nil
		}
		if src.id == provider.Pixiv && q.Command == "p" && q.Tag != "" && len(b.Works) > 0 && b.Next != "" && rand.IntN(3) == 0 {
			if more, ok := next(b.Next); ok {
				b.Works = append(more.Works, b.Works...)
				b.Next = more.Next
			}
		}

		for {
			for _, work := range b.Works {
				if ctx.Err() != nil || !yield(work) {
					return
				}
			}
			more, ok := next(b.Next)
			if !ok {
				return
			}
			b = more
		}
	}
}
