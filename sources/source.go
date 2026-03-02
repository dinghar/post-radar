package sources

import (
	"context"
	"time"
)

type Post struct {
	ID        string
	Source    string // "reddit" | "hn" | "twitter"
	Title     string
	Body      string
	URL       string
	Author    string
	CreatedAt time.Time
	Score     int // upvotes/likes

	// Filled in by LLM scorer
	RelevanceScore  int    `json:"relevance_score"`
	RelevanceReason string `json:"relevance_reason"`
	ProductName     string // which product this matched
}

type Source interface {
	Name() string
	Fetch(ctx context.Context, keywords []string, since time.Time) ([]Post, error)
}
