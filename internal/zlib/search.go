package zlib

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"unicode"
)

var doiPattern = regexp.MustCompile(`^10\.[0-9]{4,9}/.+$`)

// ArticleDOI recognizes a whole DOI, including resolver links copied from a
// browser. Decode only URL paths. Punctuation and plus signs can be part of a DOI.
func ArticleDOI(query string) string {
	s := strings.TrimSpace(query)
	switch {
	case len(s) >= 4 && strings.EqualFold(s[:4], "doi:"):
		s = strings.TrimSpace(s[4:])
	case !strings.HasPrefix(s, "10."):
		u, err := url.Parse(s)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil ||
			(!strings.EqualFold(u.Host, "doi.org") && !strings.EqualFold(u.Host, "dx.doi.org")) {
			return ""
		}
		s = strings.TrimPrefix(u.Path, "/")
	}
	if !doiPattern.MatchString(s) || strings.IndexFunc(s, unicode.IsSpace) >= 0 || strings.IndexFunc(s, unicode.IsControl) >= 0 {
		return ""
	}
	return s
}

// ForQuery resolves automatic catalog choice without changing the saved filters.
// Book format preferences should not hide article PDFs. Explicit filters still apply.
func (opts *SearchOptions) ForQuery(query string) SearchOptions {
	var out SearchOptions
	if opts != nil {
		out = *opts
	}
	if out.ContentType == "" && ArticleDOI(query) != "" {
		out.ContentType = "article"
	}
	if out.ContentType == "article" && out.DefaultFormats {
		out.Extensions = nil
	}
	return out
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
