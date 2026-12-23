package command

import (
	"context"
	"sync"
)

// queue runs one request per user at a time, so that a balance checked before
// sending is not spent twice by parallel requests.
type queue struct {
	mu   sync.Mutex
	busy map[string]chan struct{}
}

// enter waits for the user's earlier request. Call leave when done.
func (q *queue) enter(ctx context.Context, user string) (leave func(), err error) {
	for {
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
