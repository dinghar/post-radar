package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"sort"
	"time"

	"github.com/spf13/cobra"

	"post-radar/matcher"
	"post-radar/notify"
	"post-radar/sources"
	"post-radar/store"
)

var configPath string

func main() {
	rootCmd := &cobra.Command{
		Use:   "post-radar",
		Short: "Monitor social media for posts relevant to your side projects",
	}

	rootCmd.PersistentFlags().StringVarP(&configPath, "config", "c", "config.yaml", "path to config file")

	rootCmd.AddCommand(scanCmd())
	rootCmd.AddCommand(digestCmd())

	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

func scanCmd() *cobra.Command {
	var dryRun bool

	cmd := &cobra.Command{
		Use:   "scan",
		Short: "Scan sources for relevant posts and send email digest",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runScan(dryRun)
		},
	}

	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "print matches to stdout instead of sending email")
	return cmd
}

func digestCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "digest",
		Short: "Show what the email digest would look like",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runScan(true)
		},
	}
	return cmd
}

func runScan(dryRun bool) error {
	cfg, err := LoadConfig(configPath)
	if err != nil {
		return fmt.Errorf("loading config: %w", err)
	}

	// Initialize seen store
	seenStore, err := store.NewSeenStore()
	if err != nil {
		return fmt.Errorf("initializing seen store: %w", err)
	}
	defer seenStore.Close()

	// Prune old entries
	if err := seenStore.Prune(30 * 24 * time.Hour); err != nil {
		log.Printf("Warning: failed to prune seen store: %v", err)
	}

	// Build source list
	var srcs []sources.Source
	if cfg.Sources.Reddit.ClientID != "" {
		srcs = append(srcs, sources.NewReddit(cfg.Sources.Reddit.ClientID, cfg.Sources.Reddit.ClientSecret))
	}
	srcs = append(srcs, sources.NewHackerNews())
	if cfg.Sources.Twitter.BearerToken != "" {
		srcs = append(srcs, sources.NewTwitter(cfg.Sources.Twitter.BearerToken))
	}

	if len(srcs) == 0 {
		return fmt.Errorf("no sources configured")
	}

	// Determine time window
	since := time.Now().Add(-24 * time.Hour)
	if cfg.Schedule.Interval != "" {
		dur, err := time.ParseDuration(cfg.Schedule.Interval)
		if err == nil {
			since = time.Now().Add(-dur)
		}
	}

	ctx := context.Background()
	scorer := matcher.NewLLMScorer(cfg.Anthropic.APIKey)

	var allMatches []sources.Post

	for _, product := range cfg.Products {
		log.Printf("Scanning for product: %s", product.Name)

		// Collect all keywords for this product
		keywords := product.Keywords

		// Fetch from all sources
		var allPosts []sources.Post
		for _, src := range srcs {
			log.Printf("  Fetching from %s...", src.Name())
			posts, err := src.Fetch(ctx, keywords, since)
			if err != nil {
				log.Printf("  Warning: %s fetch failed: %v", src.Name(), err)
				continue
			}
			log.Printf("  Found %d posts from %s", len(posts), src.Name())
			allPosts = append(allPosts, posts...)
		}

		if len(allPosts) == 0 {
			log.Printf("  No posts found for %s", product.Name)
			continue
		}

		// Filter out already-seen posts
		var postIDs []string
		postMap := make(map[string]sources.Post)
		for _, p := range allPosts {
			postIDs = append(postIDs, p.ID)
			postMap[p.ID] = p
		}

		unseenIDs, err := seenStore.FilterUnseen(postIDs)
		if err != nil {
			return fmt.Errorf("filtering seen posts: %w", err)
		}

		var unseenPosts []sources.Post
		for _, id := range unseenIDs {
			unseenPosts = append(unseenPosts, postMap[id])
		}

		log.Printf("  %d unseen posts (out of %d total)", len(unseenPosts), len(allPosts))

		if len(unseenPosts) == 0 {
			continue
		}

		// Keyword pre-filter
		filtered := matcher.KeywordFilter(unseenPosts, keywords)
		log.Printf("  %d posts passed keyword filter", len(filtered))

		if len(filtered) == 0 {
			// Mark all as seen even if they didn't pass keyword filter
			for _, p := range unseenPosts {
				_ = seenStore.MarkSeen(p.ID, p.Source)
			}
			continue
		}

		// LLM relevance scoring
		log.Printf("  Scoring %d posts with Claude...", len(filtered))
		scored, err := scorer.ScorePosts(ctx, filtered, product.Name, product.Description)
		if err != nil {
			return fmt.Errorf("scoring posts for %s: %w", product.Name, err)
		}
		log.Printf("  %d posts scored >= 6", len(scored))

		allMatches = append(allMatches, scored...)

		// Mark all unseen posts as seen
		for _, p := range unseenPosts {
			_ = seenStore.MarkSeen(p.ID, p.Source)
		}
	}

	if len(allMatches) == 0 {
		log.Println("No relevant matches found.")
		return nil
	}

	// Sort by relevance score descending
	sort.Slice(allMatches, func(i, j int) bool {
		return allMatches[i].RelevanceScore > allMatches[j].RelevanceScore
	})

	if dryRun {
		fmt.Printf("\n=== Post Radar Results: %d matches ===\n\n", len(allMatches))
		for _, p := range allMatches {
			title := p.Title
			if title == "" {
				title = p.Body
				if len(title) > 80 {
					title = title[:80] + "..."
				}
			}
			fmt.Printf("[%s] (score: %d/10) %s\n", p.Source, p.RelevanceScore, title)
			fmt.Printf("  URL: %s\n", p.URL)
			fmt.Printf("  Product: %s\n", p.ProductName)
			fmt.Printf("  Reason: %s\n\n", p.RelevanceReason)
		}
		return nil
	}

	// Send email digest
	emailCfg := notify.EmailConfig{
		SMTPHost: cfg.Email.SMTPHost,
		SMTPPort: cfg.Email.SMTPPort,
		Username: cfg.Email.Username,
		Password: cfg.Email.Password,
		From:     cfg.Email.From,
		To:       cfg.Email.To,
	}

	if err := notify.SendDigest(emailCfg, allMatches); err != nil {
		return fmt.Errorf("sending digest: %w", err)
	}

	log.Printf("Digest sent with %d matches!", len(allMatches))
	return nil
}
