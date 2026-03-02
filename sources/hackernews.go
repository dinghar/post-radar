package sources

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

type HackerNews struct {
	client *http.Client
}

func NewHackerNews() *HackerNews {
	return &HackerNews{
		client: &http.Client{Timeout: 30 * time.Second},
	}
}

func (h *HackerNews) Name() string { return "hn" }

func (h *HackerNews) Fetch(ctx context.Context, keywords []string, since time.Time) ([]Post, error) {
	var posts []Post
	seen := make(map[string]bool)

	for _, kw := range keywords {
		results, err := h.search(ctx, kw, since)
		if err != nil {
			return nil, fmt.Errorf("searching HN for %q: %w", kw, err)
		}
		for _, p := range results {
			if !seen[p.ID] {
				seen[p.ID] = true
				posts = append(posts, p)
			}
		}
	}

	return posts, nil
}

func (h *HackerNews) search(ctx context.Context, query string, since time.Time) ([]Post, error) {
	params := url.Values{
		"query":          {query},
		"tags":           {"story"},
		"numericFilters": {"created_at_i>" + strconv.FormatInt(since.Unix(), 10)},
		"hitsPerPage":    {"100"},
	}

	reqURL := "https://hn.algolia.com/api/v1/search_by_date?" + params.Encode()
	req, err := http.NewRequestWithContext(ctx, "GET", reqURL, nil)
	if err != nil {
		return nil, err
	}

	resp, err := h.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HN search failed with status %d", resp.StatusCode)
	}

	var result struct {
		Hits []struct {
			ObjectID    string `json:"objectID"`
			Title       string `json:"title"`
			URL         string `json:"url"`
			Author      string `json:"author"`
			Points      int    `json:"points"`
			CreatedAtI  int64  `json:"created_at_i"`
			StoryText   string `json:"story_text"`
		} `json:"hits"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decoding HN response: %w", err)
	}

	var posts []Post
	for _, hit := range result.Hits {
		postURL := hit.URL
		if postURL == "" {
			postURL = "https://news.ycombinator.com/item?id=" + hit.ObjectID
		}
		posts = append(posts, Post{
			ID:        "hn_" + hit.ObjectID,
			Source:    "hn",
			Title:     hit.Title,
			Body:      hit.StoryText,
			URL:       postURL,
			Author:    hit.Author,
			CreatedAt: time.Unix(hit.CreatedAtI, 0),
			Score:     hit.Points,
		})
	}

	return posts, nil
}
