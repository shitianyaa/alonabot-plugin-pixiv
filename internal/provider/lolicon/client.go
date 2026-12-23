package lolicon

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/model"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/network"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/provider"
)

// aiGenerated is the aiType value of AI works. 0 is unknown and 1 is not AI.
const aiGenerated = 2

type Client struct{ HTTP *http.Client }

func (c Client) Fetch(ctx context.Context, q model.Query, _ string) (model.Batch, error) {
	var batch model.Batch
	terms := strings.Fields(q.Tag)
	if len(terms) > 3 {
		return batch, provider.ErrAPI
	}
	size := map[string]string{"original": "original", "large": "regular", "medium": "small"}[q.Quality]
	params := url.Values{"num": {"20"}, "tag": terms, "size": {size}, "r18": {"0"}, "excludeAI": {strconv.FormatBool(q.ExcludeAI)}}
	if q.Adult {
		params.Set("r18", "2")
	}
	if q.Portrait {
		params.Set("aspectRatio", fmt.Sprintf("gt%glt%g", model.PortraitMin, model.PortraitMax))
	}
	req, err := http.NewRequestWithContext(ctx, "GET", "https://api.lolicon.app/setu/v2?"+params.Encode(), nil)
	if err != nil {
		return batch, provider.ErrAPI
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return batch, provider.ErrAPI
	}
	var result struct {
		Error string
		Data  []struct {
			PID           int64
			P             int
			Title, Author string
			Width, Height int
			Tags          []string
			R18           *bool
			AIType        int
			URLs          map[string]string
		}
	}
	if network.JSON(resp, &result) != nil || result.Error != "" || result.Data == nil {
		return batch, provider.ErrAPI
	}
	for _, x := range result.Data {
		rating := -1
		if x.R18 != nil {
			rating = 0
			if *x.R18 {
				rating = 1
			}
		}
		batch.Works = append(batch.Works, model.Work{
			PID: strconv.FormatInt(x.PID, 10), Title: x.Title, Author: x.Author, URL: x.URLs[size], Tags: x.Tags,
			Page: x.P + 1, Width: x.Width, Height: x.Height, Rating: rating, AI: x.AIType == aiGenerated,
		})
	}
	return batch, nil
}
