package app

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newSEOTestServer(t *testing.T) (*Server, string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte(`<!doctype html><html lang="ru"><head><title>Галактика юмора</title></head><body><div id="root"></div></body></html>`), 0o600); err != nil {
		t.Fatalf("write index.html: %v", err)
	}
	server, err := New(Config{SiteURL: "https://jokegalaxy.ru", FrontendDist: dir})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	t.Cleanup(server.Close)
	return server, dir
}

func seoRequest(server *Server, method, path string) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	server.Handler().ServeHTTP(recorder, httptest.NewRequest(method, path, nil))
	return recorder
}

func TestHomePageRendersCrawlableContent(t *testing.T) {
	server, _ := newSEOTestServer(t)
	response := seoRequest(server, http.MethodGet, "/")
	if response.Code != http.StatusOK {
		t.Fatalf("GET / status = %d, want 200", response.Code)
	}
	body := response.Body.String()
	for _, want := range []string{`id="seo-prerender"`, "Галактика юмора — русские шутки", "/cluster/puns", "/jokes", "/rules"} {
		if !strings.Contains(body, want) {
			t.Errorf("GET / body missing %q", want)
		}
	}
	if !strings.Contains(body, `<div id="root"></div>`) {
		t.Error("GET / must keep the React mount point")
	}
}

func TestUnknownRouteReturnsNoindex404(t *testing.T) {
	server, _ := newSEOTestServer(t)
	response := seoRequest(server, http.MethodGet, "/definitely-not-a-page")
	if response.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", response.Code)
	}
	if got := response.Header().Get("X-Robots-Tag"); !strings.Contains(got, "noindex") {
		t.Errorf("X-Robots-Tag = %q, want noindex", got)
	}
	if !strings.Contains(response.Body.String(), "Страница не найдена") {
		t.Error("404 page should explain the error to the visitor")
	}
}

func TestKnownClientRoutesStillServeTheApp(t *testing.T) {
	server, _ := newSEOTestServer(t)
	for _, path := range []string{"/standup", "/favorites", "/user/me"} {
		response := seoRequest(server, http.MethodGet, path)
		if response.Code != http.StatusOK {
			t.Errorf("GET %s status = %d, want 200", path, response.Code)
		}
	}
}

// Seller documents are listed in the sitemap, so they must answer with real
// content and their own canonical URL instead of the empty SPA shell.
func TestLegalPagesAreServerRendered(t *testing.T) {
	server, _ := newSEOTestServer(t)
	t.Setenv("SELLER_NAME", "Иван Тестов")
	t.Setenv("SELLER_INN", "770000000001")
	t.Setenv("SELLER_EMAIL", "seller@example.com")
	for _, path := range []string{"/payments", "/offer", "/requisites"} {
		response := seoRequest(server, http.MethodGet, path)
		if response.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d, want 200", path, response.Code)
		}
		body := response.Body.String()
		if !strings.Contains(body, `rel="canonical" href="https://jokegalaxy.ru`+path+`"`) {
			t.Errorf("GET %s must point canonical to itself", path)
		}
		if !strings.Contains(body, `id="seo-prerender"`) || !strings.Contains(body, `id="root"`) {
			t.Errorf("GET %s must keep server content and the React mount point", path)
		}
		if !strings.Contains(body, `content="index, follow`) {
			t.Errorf("GET %s must be indexable", path)
		}
	}
	payments := seoRequest(server, http.MethodGet, "/payments").Body.String()
	// The React bundle reads the same seller data instead of its build-time copy.
	for _, want := range []string{"Пакет из 50 генераций — 50 ₽", "ЮKassa", "seller@example.com", `id="seller-config"`, `"inn":"770000000001"`} {
		if !strings.Contains(payments, want) {
			t.Errorf("GET /payments missing %q", want)
		}
	}
	offer := seoRequest(server, http.MethodGet, "/offer").Body.String()
	for _, want := range []string{"Иван Тестов", "770000000001", "Публичная оферта"} {
		if !strings.Contains(offer, want) {
			t.Errorf("GET /offer missing %q", want)
		}
	}
	requisites := seoRequest(server, http.MethodGet, "/requisites").Body.String()
	if !strings.Contains(requisites, "770000000001") || !strings.Contains(requisites, "самозанятый") {
		t.Error("GET /requisites should list the seller details")
	}
}

// A sitemap that claims "today" for every URL on every request teaches crawlers
// to ignore lastmod, so documents must carry their real revision date.
func TestSitemapKeepsHonestLastModified(t *testing.T) {
	server, _ := newSEOTestServer(t)
	static := seoRequest(server, http.MethodGet, "/sitemap-static.xml").Body.String()
	if !strings.Contains(static, "<loc>https://jokegalaxy.ru/offer</loc>\n    <lastmod>"+legalStaticLastmod+"</lastmod>") {
		t.Errorf("/sitemap-static.xml must date /offer with the document revision, got: %s", static)
	}
	index := seoRequest(server, http.MethodGet, "/sitemap.xml").Body.String()
	if strings.Contains(index, "sitemap-jokes-1.xml</loc>\n    <lastmod>") {
		t.Error("the sitemap index should not stamp child maps with a fresh date")
	}
}

func TestSitemapIndexListsChildMaps(t *testing.T) {
	server, _ := newSEOTestServer(t)
	index := seoRequest(server, http.MethodGet, "/sitemap.xml").Body.String()
	for _, want := range []string{"<sitemapindex", "/sitemap-static.xml", "/sitemap-jokes-1.xml", "/sitemap-users-1.xml", "/sitemap-tags-1.xml"} {
		if !strings.Contains(index, want) {
			t.Errorf("/sitemap.xml missing %q", want)
		}
	}
	static := seoRequest(server, http.MethodGet, "/sitemap-static.xml").Body.String()
	if !strings.Contains(static, "<urlset") || !strings.Contains(static, "/jokes") || !strings.Contains(static, "/rules") {
		t.Errorf("/sitemap-static.xml unexpected body: %s", static)
	}
	if response := seoRequest(server, http.MethodGet, "/sitemap-unknown-1.xml"); response.Code != http.StatusNotFound {
		t.Errorf("unknown child sitemap status = %d, want 404", response.Code)
	}
}

func TestJokeAndRulesPagesExposeStructuredData(t *testing.T) {
	server, _ := newSEOTestServer(t)
	joke := Joke{ID: "7", Text: "Шутка про сервер, который ушёл в отпуск", Triggers: []string{"сервер"}, Cluster: Cluster{Slug: "it", Name: "IT"}, Author: Author{ID: "1", Username: "tester"}}
	server.cacheJoke(joke)
	response := seoRequest(server, http.MethodGet, "/joke/7")
	if response.Code != http.StatusOK {
		t.Fatalf("GET /joke/7 status = %d, want 200", response.Code)
	}
	body := response.Body.String()
	for _, want := range []string{"application/ld+json", "SocialMediaPosting", "og:image", "twitter:card", `rel="canonical" href="https://jokegalaxy.ru/joke/7"`} {
		if !strings.Contains(body, want) {
			t.Errorf("GET /joke/7 missing %q", want)
		}
	}
	rules := seoRequest(server, http.MethodGet, "/rules").Body.String()
	if !strings.Contains(rules, "Правила сообщества JokeGalaxy") || !strings.Contains(rules, "Что публиковать нельзя") {
		t.Error("GET /rules should be server-rendered with the rules text")
	}
}

func TestIndexNowKeyFileIsServedWhenConfigured(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte(`<!doctype html><html><body><div id="root"></div></body></html>`), 0o600); err != nil {
		t.Fatalf("write index.html: %v", err)
	}
	server, err := New(Config{SiteURL: "https://jokegalaxy.ru", FrontendDist: dir, IndexNowKey: "abc123"})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	t.Cleanup(server.Close)
	response := seoRequest(server, http.MethodGet, "/abc123.txt")
	if response.Code != http.StatusOK || strings.TrimSpace(response.Body.String()) != "abc123" {
		t.Fatalf("GET /abc123.txt = %d %q, want 200 abc123", response.Code, response.Body.String())
	}
	if other := seoRequest(server, http.MethodGet, "/other.txt"); other.Code != http.StatusNotFound {
		t.Errorf("GET /other.txt status = %d, want 404", other.Code)
	}
}

func TestVerificationMetaTagsComeFromEnvironment(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte(`<!doctype html><html><head></head><body><div id="root"></div></body></html>`), 0o600); err != nil {
		t.Fatalf("write index.html: %v", err)
	}
	server, err := New(Config{SiteURL: "https://jokegalaxy.ru", FrontendDist: dir, YandexVerification: "ya-token", GoogleVerification: "go-token"})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	t.Cleanup(server.Close)
	for _, path := range []string{"/", "/jokes", "/rules", "/standup", "/favorites", "/user/me", "/payments", "/seo"} {
		body := seoRequest(server, http.MethodGet, path).Body.String()
		if !strings.Contains(body, `name="yandex-verification" content="ya-token"`) {
			t.Errorf("GET %s missing Yandex verification tag", path)
		}
		if !strings.Contains(body, `name="google-site-verification" content="go-token"`) {
			t.Errorf("GET %s missing Google verification tag", path)
		}
	}
}

// Google treats /path/ and /path as different URLs; one permanent redirect
// keeps a single canonical address per document.
func TestTrailingSlashAndIndexHtmlRedirect(t *testing.T) {
	server, _ := newSEOTestServer(t)
	cases := map[string]string{
		"/jokes/":          "/jokes",
		"/rules/?x=1":      "/rules?x=1",
		"/cluster/puns/":   "/cluster/puns",
		"/index.html":      "/",
	}
	for path, want := range cases {
		response := seoRequest(server, http.MethodGet, path)
		if response.Code != http.StatusMovedPermanently {
			t.Errorf("GET %s status = %d, want 301", path, response.Code)
			continue
		}
		if got := response.Header().Get("Location"); got != want {
			t.Errorf("GET %s redirects to %q, want %q", path, got, want)
		}
	}
	// An unknown address still answers 404 instead of redirecting into a dead end.
	if response := seoRequest(server, http.MethodGet, "/not-a-page/"); response.Code != http.StatusNotFound {
		t.Errorf("GET /not-a-page/ status = %d, want 404", response.Code)
	}
}

// The site graph on "/" is what Google uses for sitelinks and the search box.
func TestHomePageDescribesSiteForSearchEngines(t *testing.T) {
	server, _ := newSEOTestServer(t)
	body := seoRequest(server, http.MethodGet, "/").Body.String()
	for _, want := range []string{`id="site-config"`, `"@type":"WebSite"`, `"@type":"SearchAction"`, `"query-input":"required name=search_term_string"`, `"@id":"https://jokegalaxy.ru/#website"`} {
		if !strings.Contains(body, want) {
			t.Errorf("GET / missing %q in the site graph", want)
		}
	}
	if strings.Contains(seoRequest(server, http.MethodGet, "/jokes").Body.String(), `id="site-config"`) {
		t.Error("the site graph belongs to the home page only")
	}
}

func TestPagesCarryBreadcrumbs(t *testing.T) {
	server, _ := newSEOTestServer(t)
	joke := Joke{ID: "9", Text: "Шутка про хлебные крошки", Triggers: []string{"навигация"}, Cluster: Cluster{Slug: "it", Name: "IT"}, Author: Author{ID: "1", Username: "tester"}}
	server.cacheJoke(joke)
	for _, path := range []string{"/joke/9", "/jokes", "/cluster/it"} {
		body := seoRequest(server, http.MethodGet, path).Body.String()
		if !strings.Contains(body, `"@type":"BreadcrumbList"`) {
			t.Errorf("GET %s missing BreadcrumbList", path)
		}
	}
	payments := seoRequest(server, http.MethodGet, "/payments").Body.String()
	if !strings.Contains(payments, `"dateModified":"2026-11-27"`) {
		t.Error("GET /payments should expose the document revision date")
	}
}

// Client-side sections have no server document, so the shell must not keep the
// home canonical and title: Google would treat them as duplicates of "/".
func TestClientSectionsDoNotClaimTheHomePage(t *testing.T) {
	server, _ := newSEOTestServer(t)
	private := map[string]string{"/favorites": "Избранное", "/user/me": "", "/seo": ""}
	for path := range private {
		response := seoRequest(server, http.MethodGet, path)
		body := response.Body.String()
		if !strings.Contains(body, `rel="canonical" href="https://jokegalaxy.ru`+path+`"`) {
			t.Errorf("GET %s must point canonical to itself", path)
		}
		if !strings.Contains(body, `name="robots" content="noindex, nofollow"`) {
			t.Errorf("GET %s must stay out of the index", path)
		}
		if got := response.Header().Get("X-Robots-Tag"); !strings.Contains(got, "noindex") {
			t.Errorf("GET %s X-Robots-Tag = %q, want noindex", path, got)
		}
	}
	standup := seoRequest(server, http.MethodGet, "/standup").Body.String()
	if !strings.Contains(standup, `<title>Студия стендапа — Галактика юмора</title>`) {
		t.Error("GET /standup must carry its own title")
	}
	if !strings.Contains(standup, `rel="canonical" href="https://jokegalaxy.ru/standup"`) || !strings.Contains(standup, "index, follow") {
		t.Error("GET /standup is public and must be indexable under its own address")
	}
}

func TestRobotsKeepsQueryUrlsOutOfTheCrawl(t *testing.T) {
	server, _ := newSEOTestServer(t)
	body := seoRequest(server, http.MethodGet, "/robots.txt").Body.String()
	if !strings.Contains(body, "Disallow: /*?") || !strings.Contains(body, "Sitemap: https://jokegalaxy.ru/sitemap.xml") {
		t.Errorf("robots.txt must block query duplicates and point at the sitemap, got: %s", body)
	}
}

func TestAdminSEORoutesRequireAdministrator(t *testing.T) {
	server, _ := newSEOTestServer(t)
	if response := seoRequest(server, http.MethodGet, "/api/admin/seo"); response.Code != http.StatusUnauthorized && response.Code != http.StatusForbidden {
		t.Errorf("GET /api/admin/seo status = %d, want 401/403", response.Code)
	}
	if response := seoRequest(server, http.MethodPost, "/api/admin/indexnow"); response.Code != http.StatusUnauthorized && response.Code != http.StatusForbidden {
		t.Errorf("POST /api/admin/indexnow status = %d, want 401/403", response.Code)
	}
}
