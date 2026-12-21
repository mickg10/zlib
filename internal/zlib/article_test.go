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
		{"a title", "a title", "article", &SearchOptions{Articles: true}},
		{"a title", "a title", "", nil},
		{"10.1234/", "10.1234/", "", nil},
		{"10.1234/a title", "10.1234/a title", "", nil},
		{"see " + doi, "see " + doi, "", nil},
	} {
		t.Run(tt.query, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
