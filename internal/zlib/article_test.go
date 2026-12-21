package zlib

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestArticleSearch(t *testing.T) {
	const doi = "10.1234/Ab(1)/c+2"
	for _, tt := range []struct {
		query, message, kind string
		opts                 *SearchOptions
	}{
		{doi, doi, "article", nil},
		{" DOI: " + doi + " ", doi, "article", nil},
		{"https://doi.org/" + doi, doi, "article", nil},
		{"http://dx.doi.org/" + doi, doi, "article", nil},
		{"a title", "a title", "article", &SearchOptions{ContentType: "article"}},
		{"a title", "a title", "", nil},
		{doi, doi, "", &SearchOptions{ContentType: "book"}},
		{"doi:\u00a0" + doi, doi, "article", nil},
		{"10.1234/a\u00a0b", "10.1234/a\u00a0b", "", nil},
		{"https://doi.org/10.1234%2FAb(1)/c+2?ref=fixture#fragment", doi, "article", nil},
		{doi, doi, "article", &SearchOptions{Extensions: []Extension{ExtEPUB}, DefaultFormats: true}},
		{"10.1234/", "10.1234/", "", nil},
		{"10.1234/a title", "10.1234/a title", "", nil},
		{"see " + doi, "see " + doi, "", nil},
	} {
		t.Run(tt.query, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.PostFormValue("extensions[]") != "" {
					t.Error("inherited book filter sent to article catalog")
				}
				if r.Method != "POST" || r.URL.Path != "/eapi/book/search" ||
					r.PostFormValue("message") != tt.message || r.PostFormValue("content_type") != tt.kind ||
					(tt.kind == "" && r.PostForm.Has("content_type")) {
					t.Errorf("unexpected search: %s %s %v", r.Method, r.URL.Path, r.PostForm)
				}
				fmt.Fprint(w, `{"success":1,"books":[]}`)
			}))
			defer srv.Close()
			c := NewClient(WithDomain(srv.URL))
			c.SetCookies(map[string]string{"remix_userid": "1", "remix_userkey": "fixture"})
			if _, err := c.Search(tt.query, 1, 10, tt.opts); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestArticleMetadata(t *testing.T) {
	c := NewClient()
	b := c.mapEAPIBook(eapiBook{ContentType: "article", Identifier: "doi: 10.1234/example", Author: "One, A; Two, B; "})
	if b.DOI != "10.1234/example" || b.ISBN != "" || len(b.Authors) != 2 || b.Authors[1] != "Two, B" {
		t.Fatalf("metadata: %+v", b)
	}
	b = c.mapEAPIBook(eapiBook{Identifier: "10.1234/example"})
	if b.DOI == "" || b.ISBN != "" {
		t.Fatalf("untyped record: %+v", b)
	}
	b = c.mapEAPIBook(eapiBook{ContentType: "article", Identifier: "other identifier"})
	if b.DOI != "" || b.ISBN != "" || b.Identifier != "other identifier" {
		t.Fatalf("other identifier: %+v", b)
	}
}
