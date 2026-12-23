package service

import (
	"fmt"
	"maps"
	"sync"
	"time"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/model"
)

// recentWindow is how long a chat does not receive the same artwork page again.
const recentWindow = 10 * time.Minute

// recent remembers the pages picked for each chat, including those still being
// sent, so that parallel requests do not pick the same one.
//
// shortcut: memory only, a restart forgets it. Store it if the window grows
// beyond the idle time after which Core puts plugins to sleep, 15 minutes by default.
type recent struct {
	mu     sync.Mutex
	picked map[string]time.Time
}

func recentKey(session string, w model.Work) string {
	return fmt.Sprintf("%s %s %d", session, w.PID, w.Page)
}

// claim reserves a page for the chat, or reports false if it was picked recently.
// With repeat, a page picked recently is reserved again.
func (r *recent) claim(session string, w model.Work, repeat bool) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	maps.DeleteFunc(r.picked, func(_ string, at time.Time) bool { return time.Since(at) >= recentWindow })
	key := recentKey(session, w)
	if _, ok := r.picked[key]; ok && !repeat {
		return false
	}
	if r.picked == nil {
		r.picked = make(map[string]time.Time)
	}
	r.picked[key] = time.Now()
	return true
}

func (r *recent) release(session string, w model.Work) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.picked, recentKey(session, w))
}
