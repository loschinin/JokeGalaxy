package app

import (
	"context"
	"encoding/json"
	"html"
	"html/template"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

func (s *Server) routes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, http.StatusOK, map[string]any{"ok": true, "database": s.db != nil}) })

	mux.HandleFunc("GET /api/clusters", s.handleClusters)
	mux.HandleFunc("GET /api/triggers", s.handlePopularTriggers)
	mux.HandleFunc("GET /api/jokes", s.handleListJokes)
	mux.HandleFunc("GET /api/map/jokes", s.handleListMapJokes)
	mux.HandleFunc("GET /api/jokes/{id}", s.handleGetJoke)
	mux.HandleFunc("POST /api/jokes/analyze", s.handleAnalyzeJoke)
	mux.HandleFunc("POST /api/jokes", s.handleCreateJoke)
	mux.HandleFunc("PATCH /api/jokes/{id}", s.handleUpdateOwnJoke)
	mux.HandleFunc("POST /api/jokes/{id}/like", s.handleLike)
	mux.HandleFunc("POST /api/jokes/{id}/favorite", s.handleFavorite)
	mux.HandleFunc("GET /api/search", s.handleSearch)
	mux.HandleFunc("GET /api/me", s.handleMe)
	mux.HandleFunc("GET /api/users/{id}", s.handleGetPublicUser)
	mux.HandleFunc("POST /api/onboarding/complete", s.handleOnboardingComplete)

	mux.HandleFunc("POST /api/standup/suggest-jokes", s.handleSuggestJokes)
	mux.HandleFunc("GET /api/standup/history", s.handleStandupHistory)
	mux.HandleFunc("GET /api/standup/draft", s.handleGetStandupDraft)
	mux.HandleFunc("PUT /api/standup/draft", s.handleSaveStandupDraft)
	mux.HandleFunc("PATCH /api/standup/history/{id}", s.handleUpdateStandupScript)
	mux.HandleFunc("POST /api/standup/generate", s.handleGenerateMonologue)
	mux.HandleFunc("POST /api/payments/create", s.handleCreatePayment)
	mux.HandleFunc("POST /api/payments/webhook", s.handlePaymentWebhook)
	mux.HandleFunc("GET /api/payments/history", s.handlePaymentHistory)
	mux.HandleFunc("POST /api/admin/import-csv", s.handleCSVImport)
	mux.HandleFunc("GET /api/admin/export-csv", s.handleAdminExportCSV)
	mux.HandleFunc("GET /api/admin/imports/{id}", s.handleImportStatus)
	mux.HandleFunc("GET /api/admin/jokes", s.handleAdminJokes)
	mux.HandleFunc("POST /api/admin/recompute-3d", s.handleAdminRecompute3D)
	mux.HandleFunc("PATCH /api/admin/jokes/{id}", s.handleAdminUpdateJoke)
	mux.HandleFunc("DELETE /api/admin/jokes/{id}", s.handleAdminDeleteJoke)
	mux.HandleFunc("GET /api/admin/payments", s.handleAdminPayments)
	mux.HandleFunc("GET /api/admin/seo", s.handleAdminSEO)
	mux.HandleFunc("POST /api/admin/indexnow", s.handleAdminPingIndexNow)

	mux.HandleFunc("GET /auth/yandex/login", s.yandexLogin)
	mux.HandleFunc("GET /auth/yandex/callback", s.yandexCallback)
	mux.HandleFunc("POST /auth/logout", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "jg_session", Value: "", Path: "/", HttpOnly: true, Secure: s.secureCookie(r), SameSite: http.SameSiteLaxMode, MaxAge: -1})
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})

	mux.HandleFunc("GET /sitemap.xml", s.handleSitemap)
	mux.HandleFunc("GET /robots.txt", s.handleRobots)
	mux.HandleFunc("GET /jokes", s.handleSSRJokes)
	mux.HandleFunc("GET /joke/{id}", s.handleSSRJoke)
	mux.HandleFunc("GET /cluster/{slug}", s.handleSSRCluster)
	mux.HandleFunc("GET /tag/{tag}", s.handleSSRTag)
	mux.HandleFunc("GET /user/me", s.handleSPA)
	mux.HandleFunc("GET /user/{id}", s.handleSSRUser)
	mux.HandleFunc("GET /rules", s.handleSSRRules)
	// The seller documents are server-rendered as well: they are listed in the
	// sitemap, so they must not answer with an empty application shell.
	mux.HandleFunc("GET /payments", s.handleSSRPayments)
	mux.HandleFunc("GET /offer", s.handleSSROffer)
	mux.HandleFunc("GET /requisites", s.handleSSRRequisites)
	mux.HandleFunc("GET /{$}", s.handleHomeSPA)
	for _, path := range []string{"/standup", "/favorites"} {
		mux.HandleFunc("GET "+path, s.handleSPA)
	}
	mux.HandleFunc("GET /admin", s.handleAdminSPA)
	mux.HandleFunc("GET /admin/", s.handleAdminSPA)

	dist := s.frontendDist()
	assetsDir := filepath.Join(dist, "assets")
	mux.Handle("GET /assets/", http.StripPrefix("/assets/", http.FileServer(http.Dir(assetsDir))))
	mux.HandleFunc("GET /og-default.png", func(w http.ResponseWriter, r *http.Request) {
		path := filepath.Join(s.frontendDist(), "og-default.png")
		if _, err := os.Stat(path); err != nil { http.NotFound(w, r); return }
		w.Header().Set("Cache-Control", "public, max-age=86400")
		http.ServeFile(w, r, path)
	})
	for _, name := range []string{"manifest.json", "sw.js", "icon.svg", "icon-192.png", "icon-512.png", "apple-touch-icon.png"} {
		filename := name
		mux.HandleFunc("GET /"+filename, func(w http.ResponseWriter, r *http.Request) {
			path := filepath.Join(dist, filename)
			if _, err := os.Stat(path); err != nil { http.NotFound(w, r); return }
			http.ServeFile(w, r, path)
		})
	}
	// The final handler routes everything else: child sitemaps, verification
	// files from the build, known client routes, and a real 404 for the rest,
	// so crawlers never index an empty application shell as a valid page.
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/api/"):
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "Маршрут не найден."})
		case strings.HasPrefix(r.URL.Path, "/sitemap-"):
			s.handleSitemapChild(w, r)
		case canonicalRedirect(w, r):
			// answered with a single 301 to the canonical address
		case r.URL.Path == "/":
			s.handleHomeSPA(w, r)
		case isVerificationFile(r.URL.Path) && s.serveDistFile(w, r):
			// yandex_*.html, google*.html and similar files placed in frontend/public
		case strings.HasSuffix(r.URL.Path, ".txt") && s.serveIndexNowKey(w, r):
			// /{INDEXNOW_KEY}.txt
		case isKnownSPAPath(r.URL.Path):
			s.handleSPA(w, r)
		default:
			s.renderNotFound(w, r)
		}
	})
	return mux
}

// canonicalRedirect answers URL variants search engines treat as duplicates of
// a real page: a trailing slash and /index.html. Each one gets one 301 to the
// canonical address, so link equity is not split between two URLs.
func canonicalRedirect(w http.ResponseWriter, r *http.Request) bool {
	path := r.URL.Path
	target := ""
	switch {
	case path == "/index.html" || path == "/index.htm":
		target = "/"
	case strings.HasSuffix(path, "/") && path != "/":
		if trimmed := strings.TrimSuffix(path, "/"); redirectTargetKnown(trimmed) {
			target = trimmed
		}
	}
	if target == "" {
		return false
	}
	if r.URL.RawQuery != "" {
		target += "?" + r.URL.RawQuery
	}
	http.Redirect(w, r, target, http.StatusMovedPermanently)
	return true
}

// redirectTargetKnown keeps the 301 rule for addresses that actually serve a
// document; an unknown path still ends with an honest 404.
func redirectTargetKnown(path string) bool {
	switch path {
	case "/jokes", "/rules", "/payments", "/offer", "/requisites", "/seo", "/standup", "/favorites", "/user/me", "/admin":
		return true
	}
	for _, prefix := range []string{"/joke/", "/cluster/", "/tag/", "/user/"} {
		if strings.HasPrefix(path, prefix) && len(path) > len(prefix) {
			return true
		}
	}
	return false
}

// isKnownSPAPath lists client-side routes that render real content; anything
// else gets a 404 instead of an empty application shell.
func isKnownSPAPath(path string) bool {
	trimmed := strings.TrimSuffix(path, "/")
	for _, known := range []string{"/standup", "/favorites", "/user/me", "/seo"} {
		if trimmed == known { return true }
	}
	return false
}

// isVerificationFile matches root-level files used to verify site ownership in
// search engines, e.g. /yandex_1a2b3c.html or /google4f5e6d.html.
func isVerificationFile(path string) bool {
	name := strings.TrimPrefix(path, "/")
	if strings.Contains(name, "/") { return false }
	lower := strings.ToLower(name)
	if !strings.HasSuffix(lower, ".html") && !strings.HasSuffix(lower, ".xml") { return false }
	return strings.HasPrefix(lower, "yandex_") || strings.HasPrefix(lower, "google") || lower == "verification.html"
}

// serveDistFile serves a root-level file from the frontend build if it exists.
func (s *Server) serveDistFile(w http.ResponseWriter, r *http.Request) bool {
	name := strings.TrimPrefix(r.URL.Path, "/")
	if strings.Contains(name, "/") || strings.Contains(name, "..") { return false }
	path := filepath.Join(s.frontendDist(), name)
	if _, err := os.Stat(path); err != nil { return false }
	http.ServeFile(w, r, path)
	return true
}

// serveIndexNowKey answers /{INDEXNOW_KEY}.txt for IndexNow verification.
func (s *Server) serveIndexNowKey(w http.ResponseWriter, r *http.Request) bool {
	key := strings.TrimSpace(s.cfg.IndexNowKey)
	if key == "" || r.URL.Path != "/"+key+".txt" { return false }
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	_, _ = w.Write([]byte(key))
	return true
}

// handleHomeSPA renders the application shell for "/" and adds a crawlable
// description of the service to the prerender block. The React app replaces
// the block on mount, so visitors see the interactive galaxy as before.
func (s *Server) handleHomeSPA(w http.ResponseWriter, r *http.Request) {
	index := filepath.Join(s.frontendDist(), "index.html")
	content, err := os.ReadFile(index)
	if err != nil { s.handleSPA(w, r); return }
	var body strings.Builder
	if err := homeSSRContent.Execute(&body, s.homeSSRData()); err != nil { s.handleSPA(w, r); return }
	config := s.homeConfigScript()
	page := strings.Replace(string(content), `<div id="root"></div>`, `<div id="seo-prerender">`+body.String()+`</div><div id="root"></div>`+string(config), 1)
	page = withVerificationTags(page, s.verificationTags())
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write([]byte(page))
}

func (s *Server) homeSSRData() map[string]any {
	clusters := s.clusterList()
	counts := make(map[string]int, len(clusters))
	type tagLink struct{ Tag, Path string }
	tags := []tagLink{}
	if s.db != nil {
		rows, err := s.db.QueryContext(context.Background(), `SELECT cluster, count(*) FROM jokes WHERE is_adult=FALSE GROUP BY cluster`)
		if err == nil { for rows.Next() { var slug string; var count int; if rows.Scan(&slug, &count) == nil { counts[slug] = count } }; rows.Close() }
	} else {
		s.mu.RLock()
		for _, joke := range s.jokes { if !joke.IsAdult { counts[joke.Cluster.Slug]++ } }
		s.mu.RUnlock()
	}
	for _, tag := range s.popularTagList(30) { tags = append(tags, tagLink{Tag: tag, Path: "/tag/" + url.PathEscape(tag)}) }
	sort.Slice(tags, func(i, j int) bool { return tags[i].Tag < tags[j].Tag })
	return map[string]any{"Clusters": clusters, "Counts": counts, "Tags": tags}
}

func (s *Server) handleAdminSPA(w http.ResponseWriter, r *http.Request) {
	user, authenticated := s.userFromRequest(r)
	if !authenticated || user.Role != "admin" {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	s.handleSPA(w, r)
}

func (s *Server) Handler() http.Handler {
	if s.mux == nil { s.mux = s.routes() }
	return s.mux
}

func (s *Server) frontendDist() string {
	if filepath.IsAbs(s.cfg.FrontendDist) { return s.cfg.FrontendDist }
	if _, err := os.Stat(s.cfg.FrontendDist); err == nil { return s.cfg.FrontendDist }
	cwd, err := os.Getwd()
	if err != nil { return s.cfg.FrontendDist }
	candidates := []string{filepath.Join(cwd, "frontend", "dist"), filepath.Join(cwd, "..", "frontend", "dist")}
	for _, candidate := range candidates { if _, err := os.Stat(candidate); err == nil { return candidate } }
	return s.cfg.FrontendDist
}

func (s *Server) handleSPA(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet { http.Error(w, "Метод не поддерживается.", http.StatusMethodNotAllowed); return }
	index := filepath.Join(s.frontendDist(), "index.html")
	content, err := os.ReadFile(index)
	if err != nil {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`<!doctype html><html lang="ru"><meta charset="utf-8"><title>Галактика юмора</title><body style="font:16px sans-serif;background:#090b15;color:#eee;padding:4rem"><h1>Галактика юмора</h1><p>Соберите интерфейс командой <code>cd frontend &amp;&amp; npm install &amp;&amp; npm run build</code>, затем обновите страницу.</p></body></html>`))
		return
	}
	s.serveAppShell(w, r, content)
}

// appShellPage describes a client-side section that has no server document of
// its own. Without these values the shared index.html would tell crawlers that
// /favorites is a copy of the home page.
type appShellPage struct {
	title       string
	description string
	// private sections stay out of the index: noindex + canonical on itself.
	private bool
}

func appShellForPath(path string) appShellPage {
	switch strings.TrimSuffix(path, "/") {
	case "/favorites":
		return appShellPage{"Избранное — Галактика юмора", "Шутки, сохранённые в избранное в Галактике юмора. Раздел виден только после входа.", true}
	case "/standup":
		return appShellPage{"Студия стендапа — Галактика юмора", "Соберите стендап-монолог из своих историй и шуток Галактики юмора.", false}
	case "/seo":
		return appShellPage{"Проверка индексации — Галактика юмора", "Служебная проверка мета-тегов подтверждения, карты сайта и IndexNow.", true}
	default: // /user/me, /admin
		return appShellPage{"Галактика юмора — JokeGalaxy", "Профиль и личные разделы Галактики юмора.", true}
	}
}

var (
	titlePattern       = regexp.MustCompile(`<title>.*?</title>`)
	headRobotsPattern  = regexp.MustCompile(`<meta name="robots" content="[^"]*"\s*/?>`)
	headCanonicalPattern = regexp.MustCompile(`(<link[^>]*rel="canonical"[^>]*href=")[^"]*(")`)
	headDescriptionPattern = regexp.MustCompile(`(<meta name="description" content=")[^"]*(")`)
)

// serveAppShell renders index.html, then rewrites its title, description,
// canonical and robots for the section the visitor opened. Missing tags are
// added, so this works for any build of index.html.
func (s *Server) serveAppShell(w http.ResponseWriter, r *http.Request, content []byte) {
	page := appShellForPath(r.URL.Path)
	document := string(content)
	attr := func(value string) string { return html.EscapeString(value) }

	document = titlePattern.ReplaceAllString(document, "<title>"+attr(page.title)+"</title>")
	if headDescriptionPattern.MatchString(document) {
		document = headDescriptionPattern.ReplaceAllString(document, `${1}`+attr(page.description)+`${2}`)
	} else {
		document = strings.Replace(document, "</head>", `<meta name="description" content="`+attr(page.description)+`"></head>`, 1)
	}
	canonical := attr(s.cfg.SiteURL + r.URL.Path)
	if headCanonicalPattern.MatchString(document) {
		document = headCanonicalPattern.ReplaceAllString(document, `${1}`+canonical+`${2}`)
	} else {
		document = strings.Replace(document, "</head>", `<link rel="canonical" href="`+canonical+`"></head>`, 1)
	}
	robots := "index, follow, max-image-preview:large, max-snippet:-1"
	if page.private {
		robots = "noindex, nofollow"
	}
	if headRobotsPattern.MatchString(document) {
		document = headRobotsPattern.ReplaceAllString(document, `<meta name="robots" content="`+robots+`">`)
	} else {
		document = strings.Replace(document, "</head>", `<meta name="robots" content="`+robots+`"></head>`, 1)
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	if page.private {
		w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	}
	_, _ = w.Write([]byte(withVerificationTags(document, s.verificationTags())))
}

// withVerificationTags injects search-engine ownership meta tags into a served
// HTML document. Every page the server returns carries them, so verification
// works whichever URL a webmaster adds to the console.
func withVerificationTags(page string, tags template.HTML) string {
	if tags == "" { return page }
	return strings.Replace(page, "</head>", string(tags)+"</head>", 1)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Не удалось прочитать запрос."})
		return false
	}
	return true
}

func pathID(r *http.Request) int64 {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 { return 0 }
	return id
}

func logRequest(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") { log.Printf("%s %s", r.Method, r.URL.Path) }
		next.ServeHTTP(w, r)
	})
}
