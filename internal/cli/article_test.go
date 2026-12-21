package cli

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/heartleo/zlib/internal/zlib"
)

// Both interfaces must be able to use a search result directly for retrieval.
func TestArticleSearchAndDownload(t *testing.T) {
	t.Setenv(zlib.EnvProxy, "")
	const record = `{"id":42,"hash":"abc","content_type":"article","title":"Fixture","identifier":"10.1234/example","extension":"pdf"}`
	const payload = "fixture file contents"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/eapi/book/search":
			if r.PostFormValue("content_type") != "article" || r.PostFormValue("message") != "fixture" ||
				r.PostFormValue("page") != "2" || r.PostFormValue("extensions[]") != "pdf" {
				t.Errorf("search filters: %v", r.PostForm)
			}
			fmt.Fprintf(w, `{"success":1,"books":[%s],"pagination":{"current":2,"total_pages":3}}`, record)
		case "/eapi/book/42/abc":
			fmt.Fprintf(w, `{"success":1,"book":%s}`, record)
		case "/eapi/book/42/abc/file":
			fmt.Fprint(w, `{"success":1,"file":{"downloadLink":"/fixture.pdf"}}`)
		case "/fixture.pdf":
			w.Header().Set("Content-Disposition", "attachment; filename=fixture.pdf")
			fmt.Fprint(w, payload)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	app := &webApp{root: t.TempDir(), client: func() (*zlib.Client, string, error) {
		c := zlib.NewClient(zlib.WithDomain(srv.URL))
		c.SetCookies(map[string]string{"remix_userid": "1", "remix_userkey": "fixture"})
		return c, "1", nil
	}}
	r := httptest.NewRequest("GET", "/?q=fixture&content_type=article&format=pdf&page=2", nil)
	r.SetPathValue("feed", "search")
	w := httptest.NewRecorder()
	app.books(w, r)
	var feed zlib.SearchResult
	if err := json.Unmarshal(w.Body.Bytes(), &feed); err != nil || len(feed.Books) != 1 || feed.Page != 2 || feed.TotalPages != 3 {
		t.Fatalf("search: %s", w.Body)
	}
	b := feed.Books[0]
	if b.ID != "42:abc" || b.ContentType != "article" || b.DOI != "10.1234/example" || b.ISBN != "" || b.DownloadURL != "" {
		t.Fatalf("article: %+v", b)
	}
	r = httptest.NewRequest("POST", "/", strings.NewReader(`{"target":"browser"}`))
	r.SetPathValue("ref", b.ID)
	w = httptest.NewRecorder()
	app.download(w, r)
	if w.Code != 200 || w.Body.String() != payload {
		t.Fatalf("download: %d %s", w.Code, w.Body)
	}

	form := newSearchFilterForm("fixture", &zlib.SearchOptions{Extensions: []zlib.Extension{zlib.ExtPDF}})
	for range 7 {
		form = searchFormStep(form, tea.KeyPressMsg{Code: tea.KeyTab})
	}
	form = searchFormStep(form, tea.KeyPressMsg{Code: tea.KeySpace})
	form = searchFormStep(form, tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	c, _, _ := app.client()
	defer c.CloseIdleConnections()
	m := newSearchSelectModel(form.query, c, form.searchOptions(), false)
	m.width, m.height = 80, 24
	next, _ := m.Update(m.fetchPage(2)())
	m = next.(searchSelectModel)
	if view := ansi.Strip(m.View().Content); !strings.Contains(view, "DOI: "+b.DOI) || strings.Contains(view, "ISBN") {
		t.Fatalf("article card:\n%s", view)
	}
	if resume, _ := m.domainSwitchRequest(); resume != "/search --articles fixture" {
		t.Fatalf("resume lost catalog: %q", resume)
	}
	refined := step(m, key("/"))
	if refined.filter.contentType != "article" {
		t.Fatal("refine lost catalog")
	}
	m = step(m, key("enter"))
	m = step(m, tea.KeyPressMsg{Code: tea.KeyRight})
	m = step(m, key("enter"))
	if m.selectedID != b.ID {
		t.Fatalf("selected %q, want %q", m.selectedID, b.ID)
	}
}

func TestArticleCatalogOverridesAndDefaults(t *testing.T) {
	const doi = "10.1234/example"
	t.Setenv(searchExtensionsEnv, "epub")
	saved, err := defaultSearchOptions()
	if err != nil {
		t.Fatal(err)
	}
	form := newSearchFilterForm(doi, saved)
	form.finishEdit()
	form.cursor = 7
	if got := form.visibleFormats(); len(got) != 0 {
		t.Fatalf("DOI inherited %v", got)
	}
	form = searchFormStep(form, key("enter"))
	opts := form.searchOptions()
	if opts.ContentType != "book" || len(form.visibleFormats()) != 1 {
		t.Fatal("book override lost the saved format")
	}
	form = searchFormStep(form, key("enter"))
	if form.searchOptions().ForQuery(doi).ContentType != "article" {
		t.Fatal("toggle back did not restore DOI detection")
	}
	form.picker, form.choice = 4, 0
	form = searchFormStep(form, tea.KeyPressMsg{Code: tea.KeySpace})
	if got := form.visibleFormats(); len(got) != 1 || got[0] != zlib.ExtEPUB {
		t.Errorf("explicit filter lost: %v", got)
	}
	if len(saved.Extensions) != 1 {
		t.Fatal("mutated saved options")
	}
}

func TestArticleMetadataForMCPAndOPDS(t *testing.T) {
	const doi = "10.1234/example"
	opts, err := searchOptsFromMCPInput(mcpSearchBooksInput{Query: "fixture", ContentType: "article"})
	if err != nil || opts == nil || opts.ContentType != "article" {
		t.Fatalf("MCP options: %+v, %v", opts, err)
	}
	if _, err := searchOptsFromMCPInput(mcpSearchBooksInput{ContentType: "unknown"}); err == nil {
		t.Fatal("unknown catalog accepted")
	}
	b := zlib.Book{ID: "42", Hash: "abc", Name: "Fixture", DOI: doi, ContentType: "article", Extension: "pdf"}
	if got := compactBookDetails(b); got.DOI != doi || got.ContentType != "article" || got.ID != "42:abc" {
		t.Fatalf("MCP detail: %+v", got)
	}
	if got := (opdsLinks{}).bookEntry("42:abc", b.Name, nil, bookFields(b), time.Time{}); got.Identifier != "doi:"+doi {
		t.Fatalf("OPDS entry: %+v", got)
	}
}
