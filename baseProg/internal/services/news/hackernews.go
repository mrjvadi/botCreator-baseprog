package news

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"
)

// hnClient fetches the current top stories from Hacker News's public,
// no-auth Firebase API. It goes through the shared safehttp client with
// a bounded body like every other news fetch (D2-P1-04); HN items are
// discovery metadata only — headline and link, never extracted text
// (LAW-BASEPROG-NEWS-22).
type hnClient struct {
	baseURL string // e.g. https://hacker-news.firebaseio.com/v0
	http    *safeHTTPClient
	limit   int
}

func (c *hnClient) Name() string                                             { return "hackernews" }
func (c *hnClient) FetchAll(ctx context.Context) (map[string]Article, error) { return c.fetchAll(ctx) }

func (c *hnClient) fetchAll(ctx context.Context) (map[string]Article, error) {
	ids, err := c.topStoryIDs(ctx)
	if err != nil {
		return nil, err
	}
	limit := c.limit
	if limit <= 0 {
		limit = 30
	}
	if len(ids) > limit {
		ids = ids[:limit]
	}

	type result struct {
		article Article
		ok      bool
	}
	results := make([]result, len(ids))
	sem := make(chan struct{}, 8)
	var wg sync.WaitGroup
	for i, id := range ids {
		wg.Add(1)
		go func(i, id int) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				return
			}
			defer func() { <-sem }()
			a, ok := c.fetchItem(ctx, id)
			results[i] = result{article: a, ok: ok}
		}(i, id)
	}
	wg.Wait()

	articles := make(map[string]Article, len(ids))
	for _, r := range results {
		if r.ok {
			articles[r.article.ID] = r.article
		}
	}
	return articles, nil
}

func (c *hnClient) topStoryIDs(ctx context.Context) ([]int, error) {
	var ids []int
	if err := c.getJSON(ctx, strings.TrimRight(c.baseURL, "/")+"/topstories.json", &ids); err != nil {
		return nil, fmt.Errorf("hackernews: top stories: %w", err)
	}
	return ids, nil
}

type hnItem struct {
	ID    int    `json:"id"`
	Title string `json:"title"`
	URL   string `json:"url"`
	Time  int64  `json:"time"`
	Type  string `json:"type"`
	Dead  bool   `json:"dead"`
}

func (c *hnClient) fetchItem(ctx context.Context, id int) (Article, bool) {
	var it hnItem
	url := fmt.Sprintf("%s/item/%d.json", strings.TrimRight(c.baseURL, "/"), id)
	if err := c.getJSON(ctx, url, &it); err != nil || it.Dead {
		return Article{}, false
	}
	title := plainText(it.Title, maxTitleRunes)
	if title == "" {
		return Article{}, false
	}
	link := validArticleURL(it.URL)
	if link == "" {
		// Ask HN / text posts, and items whose URL is unsafe, link to
		// the HN discussion itself; an unsafe URL is never stored.
		link = fmt.Sprintf("https://news.ycombinator.com/item?id=%d", it.ID)
	}
	return enforceLicense(Article{
		ID:               strconv.Itoa(it.ID),
		Title:            title,
		URL:              link,
		CanonicalURL:     link,
		Source:           "hackernews",
		Publisher:        "Hacker News",
		Attribution:      "Hacker News",
		LicenseMode:      LicenseDiscovery,
		Language:         "en",
		ExtractionStatus: ExtractionMetadataOnly,
		PublishedAt:      hnPublishedAt(it.Time),
		DiscoveredAt:     time.Now().UTC(),
	}), true
}

func hnPublishedAt(unix int64) string {
	if unix <= 0 {
		return ""
	}
	return time.Unix(unix, 0).UTC().Format("2006-01-02 15:04:05")
}

func (c *hnClient) getJSON(ctx context.Context, url string, out any) error {
	resp, err := c.http.Get(ctx, url, 1<<20)
	if err != nil {
		return err
	}
	return json.Unmarshal(resp.Body, out)
}
