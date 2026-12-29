package gallery

import (
	"context"
	"sync"
)

// queue 让同一用户的请求依次执行，避免并发请求重复占用或冲突。零值可用。
type queue struct {
	mu   sync.Mutex
	busy map[string]chan struct{} // 用户当前请求结束时关闭的通道。
}

// enter 等待用户之前的请求结束，完成后须调用 leave。ctx 结束时返回错误。
func (q *queue) enter(ctx context.Context, user string) (leave func(), err error) {
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		q.mu.Lock()
		done, waiting := q.busy[user]
		if !waiting {
			if q.busy == nil {
				q.busy = make(map[string]chan struct{})
			}
			done = make(chan struct{})
			q.busy[user] = done
			q.mu.Unlock()
			return func() {
				q.mu.Lock()
				delete(q.busy, user)
				q.mu.Unlock()
				close(done)
			}, nil
		}
		q.mu.Unlock()
		select {
		case <-done:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}
