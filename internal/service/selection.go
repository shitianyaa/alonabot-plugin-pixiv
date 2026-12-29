package service

import (
	"context"
	"iter"
	"math/rand/v2"
	"time"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/model"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/provider"
)

// maxBatches 是一次请求最多处理的候选批数。
const maxBatches = 3

func shuffle(works []model.Work) {
	rand.Shuffle(len(works), func(i, j int) { works[i], works[j] = works[j], works[i] })
}

// candidates 从第一批 b 开始依次给出候选，用完后向同一图源取下一批。
// 调用方得到足够的图片后停止迭代，就不会再发出请求。
func candidates(ctx context.Context, src provider.Provider, q model.Query, b model.Batch, timeout time.Duration, seed model.Work) iter.Seq2[model.Work, error] {
	return func(yield func(model.Work, error) bool) {
		paged := src.Traits().Paged
		batches := 1
		cursors := map[string]bool{}
		var failure error
		next := func(cursor string) (model.Batch, bool) {
			if batches >= maxBatches || ctx.Err() != nil || q.Mode == model.Artwork {
				return model.Batch{}, false
			}
			// 分页的图源没有新游标就是到底了，随机的图源可以直接再取一批。
			if paged {
				if cursor == "" || cursors[cursor] {
					return model.Batch{}, false
				}
				cursors[cursor] = true
			}
			batches++
			more, err := fetch(ctx, src, q, cursor, timeout)
			failure = err
			return more, err == nil
		}

		// 1. 关键词搜索总是从最新作品开始，三分之一的机会先看下一页，让较早的作品也能出现。
		if paged && q.Mode == model.Search && q.Tag != "" && len(b.Works) > 0 && b.Next != "" && rand.IntN(3) == 0 {
			if more, ok := next(b.Next); ok {
				b.Works = append(more.Works, b.Works...)
				b.Next = more.Next
			}
		}

		// 2. 逐个给出候选，用完再取下一批。
		for {
			for _, work := range orderAuthor(b.Works, seed) {
				if ctx.Err() != nil || !yield(work, nil) {
					return
				}
			}
			more, ok := next(b.Next)
			if !ok {
				if failure != nil {
					yield(model.Work{}, failure)
				}
				return
			}
			b = more
		}
	}
}
