package matcher

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/option"
	"post-radar/sources"
)

type LLMScorer struct {
	client         anthropic.Client
	concurrency    int
	minScore       int
}

type scoreResponse struct {
	Score  int    `json:"score"`
	Reason string `json:"reason"`
}

func NewLLMScorer(apiKey string) *LLMScorer {
	return &LLMScorer{
		client:      anthropic.NewClient(option.WithAPIKey(apiKey)),
		concurrency: 5,
		minScore:    6,
	}
}

func (s *LLMScorer) ScorePosts(ctx context.Context, posts []sources.Post, productName, productDescription string) ([]sources.Post, error) {
	type result struct {
		post sources.Post
		err  error
	}

	results := make(chan result, len(posts))
	sem := make(chan struct{}, s.concurrency)
	var wg sync.WaitGroup

	for _, p := range posts {
		wg.Add(1)
		go func(post sources.Post) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			scored, err := s.scorePost(ctx, post, productName, productDescription)
			results <- result{post: scored, err: err}
		}(p)
	}

	go func() {
		wg.Wait()
		close(results)
	}()

	var scored []sources.Post
	var firstErr error
	for r := range results {
		if r.err != nil {
			if firstErr == nil {
				firstErr = r.err
			}
			continue
		}
		if r.post.RelevanceScore >= s.minScore {
			scored = append(scored, r.post)
		}
	}

	if firstErr != nil && len(scored) == 0 {
		return nil, firstErr
	}

	return scored, nil
}

func (s *LLMScorer) scorePost(ctx context.Context, post sources.Post, productName, productDescription string) (sources.Post, error) {
	content := post.Title
	if post.Body != "" {
		content += "\n" + post.Body
	}
	// Truncate very long posts
	if len(content) > 2000 {
		content = content[:2000]
	}

	prompt := fmt.Sprintf(`You are evaluating social media posts for relevance to a product.

Product: %s
Description: %s

Post (from %s):
%s

Rate how relevant this post is for finding potential users or engagement opportunities (1-10).
- 1-3: Not relevant
- 4-5: Tangentially related
- 6-7: Relevant, someone looking for this kind of tool
- 8-10: Highly relevant, directly asking for or discussing this kind of product

Reply with ONLY valid JSON: {"score": <number>, "reason": "<brief reason>"}`,
		productName, productDescription, post.Source, content)

	resp, err := s.client.Messages.New(ctx, anthropic.MessageNewParams{
		Model:     "claude-haiku-4-5-20251001",
		MaxTokens: 150,
		Messages: []anthropic.MessageParam{
			anthropic.NewUserMessage(anthropic.NewTextBlock(prompt)),
		},
	})
	if err != nil {
		return post, fmt.Errorf("claude API error: %w", err)
	}

	var text string
	for _, block := range resp.Content {
		if block.Type == "text" {
			text = block.Text
			break
		}
	}

	var sr scoreResponse
	if err := json.Unmarshal([]byte(text), &sr); err != nil {
		return post, fmt.Errorf("parsing LLM response %q: %w", text, err)
	}

	post.RelevanceScore = sr.Score
	post.RelevanceReason = sr.Reason
	post.ProductName = productName
	return post, nil
}
