package news

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"time"
)

// hnClient fetches the current top stories from Hacker News's public,
// no-auth Firebase API (https://github.com/HackerNews/API) — a free JSON
// source with no signup required, unlike most news APIs.
type hnClient struct {
	baseURL string // e.g. https://hacker-news.firebaseio.com/v0
	http    *http.Client
	limit   int // how many top stories to fetch per cycle
}

func (c *hnClient) Name() string                                             { return "hackernews" }
func (c *hnClient) FetchAll(ctx context.Context) (map[string]Article, error) { return c.fetchAll(ctx) }

// fetchAll gets the current top-story ID list, then fetches each story's
// details concurrently (bounded), skipping any item missing a title —
// HN's API can return null for deleted/dead items.
func (c *hnClient) fetchAll(ctx context.Context) (map[string]Article, error) {
	ids, err := c.topStoryIDs(ctx)
	if err != nil {
		return nil, err
	}
	if len(ids) > c.limit {
		ids = ids[:c.limit]
	}

	type result struct {
		article Article
		ok      bool
	}
	results := make([]result, len(ids))
	sem := make(chan struct{}, 8) // bounded concurrency — be a polite client
	var wg sync.WaitGroup
	for i, id := range ids {
		wg.Add(1)
		go func(i, id int) {
			defer wg.Done()
			sem <- struct{}{}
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
	if err := c.getJSON(ctx, c.baseURL+"/topstories.json", &ids); err != nil {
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

// fetchItem returns ok=false for items with no usable title (deleted,
// dead, or a null response for an ID that no longer resolves).
func (c *hnClient) fetchItem(ctx context.Context, id int) (Article, bool) {
	var it hnItem
	url := fmt.Sprintf("%s/item/%d.json", c.baseURL, id)
	if err := c.getJSON(ctx, url, &it); err != nil || it.Title == "" || it.Dead {
		return Article{}, false
	}
	link := it.URL
	if link == "" {
		// Ask HN / text posts have no external URL — link to the HN
		// discussion itself instead of leaving it empty.
		link = fmt.Sprintf("https://news.ycombinator.com/item?id=%d", it.ID)
	}
	return Article{
		ID:               strconv.Itoa(it.ID),
		Title:            it.Title,
		URL:              link,
		CanonicalURL:     link,
		Source:           "hackernews",
		Publisher:        "Hacker News",
		Language:         "en",
		ExtractionStatus: ExtractionMetadataOnly,
		PublishedAt:      time.Unix(it.Time, 0).UTC().Format("2006-01-02 15:04:05"),
		DiscoveredAt:     time.Now().UTC(),
	}, true
}

func (c *hnClient) getJSON(ctx context.Context, url string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected status %d", resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}
