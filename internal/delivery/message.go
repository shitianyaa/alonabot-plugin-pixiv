package delivery

import (
	"fmt"
	"strings"

	"github.com/AlonaBot/AlonaBot/sdk/message"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/model"
)

func artworkChain(w model.Work, img message.ImageSegment, show bool) message.Chain {
	chain := message.Chain{img}
	if !show {
		return chain
	}
	label := "PID " + w.PID
	if title := strings.Join(strings.Fields(w.Title), " "); title != "" {
		label = title + " · " + label
	}
	if w.Pages > 1 || w.Page > 1 {
		label += fmt.Sprintf(" · 第 %d 页", w.Page)
	}
	return append(chain, message.Text(label))
}
