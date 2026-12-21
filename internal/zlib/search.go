package zlib

import (
	"context"
	"fmt"
	"regexp"
	"strings"
)

// Match a whole identifier so a title mentioning a DOI remains a keyword search.
// Keep the suffix intact, including punctuation and additional slashes.
var doiPattern = regexp.MustCompile(`(?i)^(?:doi:\s*|https?://(?:dx\.)?doi\.org/)?(10\.[0-9]{4,9}/[^[:space:]]+)$`)

// ArticleDOI returns the bare DOI, or an empty string for other queries.
func ArticleDOI(query string) string {
	if match := doiPattern.FindStringSubmatch(strings.TrimSpace(query)); match != nil {
		return match[1]
	}
	return ""
}

func (c *Client) Search(query string, page, count int, opts *SearchOptions) (SearchResult, error) {
	return c.SearchContext(context.Background(), query, page, count, opts)
}

// SearchContext is Search with cancellation support.
func (c *Client) SearchContext(ctx context.Context, query string, page, count int, opts *SearchOptions) (SearchResult, error) {
	if !c.loggedIn {
		return SearchResult{}, ErrNotLoggedIn
	}
	if query == "" {
		return SearchResult{}, ErrEmptyQuery
	}
	if count <= 0 {
		count = 10
	}
	if count > 50 {
		count = 50
	}
	if page <= 0 {
		page = 1
	}
	return c.searchEAPIContext(ctx, query, page, count, opts)
}

// FullTextSearch is unavailable because the mobile EAPI has no verified
// equivalent to the website's full-text search.
func (c *Client) FullTextSearch(query string, page, count int, opts *FullTextSearchOptions) (SearchResult, error) {
	if !c.loggedIn {
		return SearchResult{}, ErrNotLoggedIn
	}
	if query == "" {
		return SearchResult{}, ErrEmptyQuery
	}
	if opts != nil && opts.Phrase && len(strings.Fields(query)) < 2 {
		return SearchResult{}, ErrPhraseMinWords
	}
	return SearchResult{}, fmt.Errorf("%w: full-text search has no verified EAPI endpoint", ErrUnsupported)
}
