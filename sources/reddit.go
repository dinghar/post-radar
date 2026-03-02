package sources

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Reddit struct {
	ClientID     string
	ClientSecret string
	accessToken  string
	tokenExpiry  time.Time
	client       *http.Client
}

func NewReddit(clientID, clientSecret string) *Reddit {
	return &Reddit{
		ClientID:     clientID,
		ClientSecret: clientSecret,
		client:       &http.Client{Timeout: 30 * time.Second},
	}
}

func (r *Reddit) Name() string { return "reddit" }

func (r *Reddit) authenticate(ctx context.Context) error {
	if r.accessToken != "" && time.Now().Before(r.tokenExpiry) {
		return nil
	}

	data := url.Values{"grant_type": {"client_credentials"}}
	req, err := http.NewRequestWithContext(ctx, "POST", "https://www.reddit.com/api/v1/access_token", strings.NewReader(data.Encode()))
	if err != nil {
		return err
	}
	req.SetBasicAuth(r.ClientID, r.ClientSecret)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", "post-radar/1.0")

	resp, err := r.client.Do(req)
	if err != nil {
		return fmt.Errorf("reddit auth request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("reddit auth failed (%d): %s", resp.StatusCode, body)
	}

	var result struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return fmt.Errorf("decoding auth response: %w", err)
	}

	r.accessToken = result.AccessToken
	r.tokenExpiry = time.Now().Add(time.Duration(result.ExpiresIn) * time.Second)
	return nil
}

func (r *Reddit) Fetch(ctx context.Context, keywords []string, since time.Time) ([]Post, error) {
	if err := r.authenticate(ctx); err != nil {
		return nil, fmt.Errorf("reddit auth: %w", err)
	}

	var posts []Post
	seen := make(map[string]bool)

	for _, kw := range keywords {
		results, err := r.search(ctx, kw, since)
		if err != nil {
			return nil, fmt.Errorf("searching reddit for %q: %w", kw, err)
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

func (r *Reddit) search(ctx context.Context, query string, since time.Time) ([]Post, error) {
	params := url.Values{
		"q":     {query},
		"sort":  {"new"},
		"t":     {"day"},
		"limit": {"100"},
	}

	reqURL := "https://oauth.reddit.com/search.json?" + params.Encode()
	req, err := http.NewRequestWithContext(ctx, "GET", reqURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+r.accessToken)
	req.Header.Set("User-Agent", "post-radar/1.0")

	resp, err := r.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("reddit search failed (%d): %s", resp.StatusCode, body)
	}

	var listing struct {
		Data struct {
			Children []struct {
				Data struct {
					ID        string  `json:"id"`
					Title     string  `json:"title"`
					Selftext  string  `json:"selftext"`
					Permalink string  `json:"permalink"`
					Author    string  `json:"author"`
					CreatedUTC float64 `json:"created_utc"`
					Score     int     `json:"score"`
				} `json:"data"`
			} `json:"children"`
		} `json:"data"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&listing); err != nil {
		return nil, fmt.Errorf("decoding reddit response: %w", err)
	}

	var posts []Post
	for _, child := range listing.Data.Children {
		d := child.Data
		createdAt := time.Unix(int64(d.CreatedUTC), 0)
		if createdAt.Before(since) {
			continue
		}
		posts = append(posts, Post{
			ID:        "reddit_" + d.ID,
			Source:    "reddit",
			Title:     d.Title,
			Body:      d.Selftext,
			URL:       "https://reddit.com" + d.Permalink,
			Author:    d.Author,
			CreatedAt: createdAt,
			Score:     d.Score,
		})
	}

	return posts, nil
}
