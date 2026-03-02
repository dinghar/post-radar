package matcher

import (
	"strings"

	"post-radar/sources"
)

// KeywordFilter filters posts by checking if any keyword appears in the title or body.
func KeywordFilter(posts []sources.Post, keywords []string) []sources.Post {
	var matched []sources.Post
	for _, p := range posts {
		titleLower := strings.ToLower(p.Title)
		bodyLower := strings.ToLower(p.Body)
		for _, kw := range keywords {
			kwLower := strings.ToLower(kw)
			if strings.Contains(titleLower, kwLower) || strings.Contains(bodyLower, kwLower) {
				matched = append(matched, p)
				break
			}
		}
	}
	return matched
}
