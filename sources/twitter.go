package sources

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

type Twitter struct {
	BearerToken string
	client      *http.Client
}

func NewTwitter(bearerToken string) *Twitter {
	return &Twitter{
		BearerToken: bearerToken,
		client:      &http.Client{Timeout: 30 * time.Second},
	}
}

func (t *Twitter) Name() string { return "twitter" }

func (t *Twitter) Fetch(ctx context.Context, keywords []string, since time.Time) ([]Post, error) {
	var posts []Post
	seen := make(map[string]bool)

	for _, kw := range keywords {
		results, err := t.search(ctx, kw, since)
		if err != nil {
			return nil, fmt.Errorf("searching Twitter for %q: %w", kw, err)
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

func (t *Twitter) search(ctx context.Context, query string, since time.Time) ([]Post, error) {
	params := url.Values{
		"query":        {query + " -is:retweet"},
		"max_results":  {"100"},
		"tweet.fields": {"created_at,public_metrics,author_id,text"},
		"start_time":   {since.UTC().Format(time.RFC3339)},
	}

	reqURL := "https://api.twitter.com/2/tweets/search/recent?" + params.Encode()
	req, err := http.NewRequestWithContext(ctx, "GET", reqURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+t.BearerToken)

	resp, err := t.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("twitter search failed (%d): %s", resp.StatusCode, body)
	}

	var result struct {
		Data []struct {
			ID        string `json:"id"`
			Text      string `json:"text"`
			CreatedAt string `json:"created_at"`
			AuthorID  string `json:"author_id"`
			PublicMetrics struct {
				LikeCount int `json:"like_count"`
			} `json:"public_metrics"`
		} `json:"data"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decoding twitter response: %w", err)
	}

	var posts []Post
	for _, tweet := range result.Data {
		createdAt, _ := time.Parse(time.RFC3339, tweet.CreatedAt)
		posts = append(posts, Post{
			ID:        "twitter_" + tweet.ID,
			Source:    "twitter",
			Title:     "",
			Body:      tweet.Text,
			URL:       "https://twitter.com/i/status/" + tweet.ID,
			Author:    tweet.AuthorID,
			CreatedAt: createdAt,
			Score:     tweet.PublicMetrics.LikeCount,
		})
	}

	return posts, nil
}
