package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"html"
	"html/template"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

var (
	styleTagPattern  = regexp.MustCompile(`<link[^>]*rel="stylesheet"[^>]*>`)
	scriptTagPattern = regexp.MustCompile(`<script[^>]*type="module"[^>]*></script>`)
)

type seoPageData struct {
	// Robots overrides the default "index, follow" line, e.g. for the
	// client-side sections that must stay out of the index.
	Robots      string
	Title       string
	Description string
	Canonical   string
	Image       string
	Content     template.HTML
	Styles      template.HTML
	Scripts     template.HTML
	JSONLD      template.JS
	// Verification carries search-engine ownership meta tags.
	Verification template.HTML
	// Config carries a JSON block the React app reads, e.g. public seller data.
	Config template.HTML
}

var seoPageTemplate = template.Must(template.New("seo").Parse(`<!doctype html>
<html lang="ru"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1, viewport-fit=cover"><meta name="theme-color" content="#090b16">
<title>{{.Title}}</title><meta name="description" content="{{.Description}}"><link rel="canonical" href="{{.Canonical}}">
<meta property="og:type" content="article"><meta property="og:locale" content="ru_RU"><meta property="og:title" content="{{.Title}}"><meta property="og:description" content="{{.Description}}"><meta property="og:url" content="{{.Canonical}}"><meta property="og:site_name" content="Галактика юмора"><meta property="og:image" content="{{.Image}}">
<meta name="twitter:card" content="summary_large_image"><meta name="twitter:title" content="{{.Title}}"><meta name="twitter:description" content="{{.Description}}"><meta name="twitter:image" content="{{.Image}}">
<link rel="icon" type="image/svg+xml" href="/icon.svg"><link rel="apple-touch-icon" sizes="180x180" href="/apple-touch-icon.png"><meta name="robots" content="{{if .Robots}}{{.Robots}}{{else}}index, follow, max-image-preview:large, max-snippet:-1{{end}}">
<link rel="manifest" href="/manifest.json">{{.Styles}}{{.Verification}}<script type="application/ld+json">{{.JSONLD}}</script></head>
<body><div id="seo-prerender">{{.Content}}</div><div id="root"></div>{{.Scripts}}{{.Config}}</body></html>`))

var jokeSSRContent = template.Must(template.New("joke-content").Funcs(template.FuncMap{"urlquery": url.QueryEscape}).Parse(`<main style="max-width:920px;margin:0 auto;padding:32px 22px;color:#eee;font:16px/1.7 system-ui,sans-serif"><header style="display:flex;align-items:center;gap:10px;margin-bottom:28px"><a href="/" style="color:#f3cf82;text-decoration:none">✦ Галактика юмора</a><span style="color:#788">/</span><a href="/cluster/{{.Joke.Cluster.Slug}}" style="color:#aaa;text-decoration:none">{{.Joke.Cluster.Name}}</a></header><article>{{if .Joke.IsAdult}}<p><strong style="color:#ff9aaf">18+ · Для взрослых</strong></p>{{end}}<h1 style="font-size:clamp(28px,5vw,48px);line-height:1.35">{{.Joke.Text}}</h1><p>Опубликовано: <a href="/user/{{.Joke.Author.ID}}" style="color:#c0aaff">{{.Joke.Author.Username}}</a> · {{.Joke.LikesCount}} оценок</p><p>Кластер: <a href="/cluster/{{.Joke.Cluster.Slug}}" style="color:{{.Joke.Cluster.Color}}">{{.Joke.Cluster.Name}}</a></p><h2>Смысловые триггеры</h2><p>{{range $i, $tag := .Joke.Triggers}}{{if $i}} · {{end}}<a href="/tag/{{urlquery $tag}}" style="color:#b9a8ff">#{{$tag}}</a>{{end}}</p></article><section><h2>Похожие шутки</h2><ul>{{range .Similar}}<li>{{if .IsAdult}}<strong style="color:#ff9aaf">18+ · Для взрослых</strong> {{end}}<a href="/joke/{{.ID}}">{{.Text}}</a> <small>— {{.Cluster.Name}}</small></li>{{else}}<li>Похожие шутки скоро появятся.</li>{{end}}</ul></section><nav><a href="/cluster/{{.Joke.Cluster.Slug}}">Ещё из этого кластера</a> · <a href="/">Открыть интерактивную галактику</a></nav></main>`))

var collectionSSRContent = template.Must(template.New("collection-content").Funcs(template.FuncMap{"urlquery": url.QueryEscape}).Parse(`<main style="max-width:1000px;margin:0 auto;padding:32px 22px;color:#eee;font:16px/1.7 system-ui,sans-serif"><header><a href="/" style="color:#f3cf82;text-decoration:none">✦ Галактика юмора</a></header><h1>{{.Title}}</h1><p>{{.Description}}</p><p>{{.Intro}}</p><section><ul>{{range .Jokes}}<li>{{if .IsAdult}}<strong style="color:#ff9aaf">18+ · Для взрослых</strong> {{end}}<a href="/joke/{{.ID}}">{{.Text}}</a><small> · <a href="/user/{{.Author.ID}}">{{.Author.Username}}</a> · <a href="/cluster/{{.Cluster.Slug}}">{{.Cluster.Name}}</a>{{range .Triggers}} · <a href="/tag/{{urlquery .}}">#{{.}}</a>{{end}}</small></li>{{else}}<li>В этой подборке пока нет шуток.</li>{{end}}</ul></section><nav aria-label="Страницы">{{if .Previous}}<a rel="prev" href="?page={{.Previous}}">← Назад</a>{{end}} <span>Страница {{.Page}}</span> {{if .Next}}<a rel="next" href="?page={{.Next}}">Дальше →</a>{{end}}</nav></main>`))

var profileSSRContent = template.Must(template.New("profile-content").Parse(`<main style="max-width:1000px;margin:0 auto;padding:32px 22px;color:#eee;font:16px/1.7 system-ui,sans-serif"><header><a href="/" style="color:#f3cf82;text-decoration:none">✦ Галактика юмора</a></header><h1>{{.User.Username}}</h1><p>{{.User.Bio}}</p><p>{{.Count}} шуток · {{.Likes}} лайков · На сайте с {{.Joined}}</p><h2>Публикации пользователя</h2><ul>{{range .Jokes}}<li>{{if .IsAdult}}<strong style="color:#ff9aaf">18+ · Для взрослых</strong> {{end}}<a href="/joke/{{.ID}}">{{.Text}}</a> · <a href="/cluster/{{.Cluster.Slug}}">{{.Cluster.Name}}</a></li>{{else}}<li>Публикаций пока нет.</li>{{end}}</ul><nav><a href="/">Исследовать галактику</a></nav></main>`))

func (s *Server) pageAssets() (template.HTML, template.HTML) {
	index, err := os.ReadFile(filepath.Join(s.frontendDist(), "index.html"))
	if err != nil {
		return "", ""
	}
	content := string(index)
	styles := styleTagPattern.FindAllString(content, -1)
	scripts := scriptTagPattern.FindAllString(content, -1)
	return template.HTML(strings.Join(styles, "")), template.HTML(strings.Join(scripts, ""))
}

// verificationTags renders site-ownership meta tags for Yandex Webmaster and
// Google Search Console. Tokens come from environment variables, so the
// repository stays free of per-site confirmation files.
func (s *Server) verificationTags() template.HTML {
	var tags []string
	if token := s.cfg.YandexVerification; token != "" {
		tags = append(tags, `<meta name="yandex-verification" content="`+html.EscapeString(token)+`">`)
	}
	if token := s.cfg.GoogleVerification; token != "" {
		tags = append(tags, `<meta name="google-site-verification" content="`+html.EscapeString(token)+`">`)
	}
	return template.HTML(strings.Join(tags, ""))
}

// homeConfigScript describes the site itself for search engines. Without
// JavaScript a crawler reads it on "/" (and only there: every other document
// would repeat the same block), which is exactly what Google expects for
// sitelinks. It also gives the React bundle the deployed site URL.
func (s *Server) homeConfigScript() template.HTML {
	graph := s.siteGraph("ru")
	graph["description"] = "Галактика юмора — русские шутки, каламбуры и стендап с поиском по словам и смыслу."
	encoded, err := json.Marshal(graph)
	if err != nil {
		return ""
	}
	return template.HTML(`<script type="application/ld+json" id="site-config">` + string(encoded) + `</script>`)
}

func (s *Server) renderSEO(w http.ResponseWriter, title, description, path string, content []byte, jsonld any) {
	var body template.HTML
	if len(content) == 0 {
		body = template.HTML(`<main style="max-width:900px;margin:0 auto;padding:40px;color:#eee;font:16px system-ui"><a href="/">✦ Галактика юмора</a><h1>Материал временно недоступен</h1><p>Попробуйте обновить страницу чуть позже.</p></main>`)
	} else {
		body = template.HTML(content)
	}
	s.renderSEOWith(w, seoPageData{Title: title, Description: description, Canonical: s.cfg.SiteURL + path, Image: s.cfg.SiteURL + "/og-default.png", Content: body}, jsonld)
}

// renderSEOWith emits a document, filling in assets, structured data and the
// ownership meta tags the caller did not set.
func (s *Server) renderSEOWith(w http.ResponseWriter, page seoPageData, jsonld any) {
	styles, scripts := s.pageAssets()
	page.Styles, page.Scripts = styles, scripts
	page.Verification = s.verificationTags()
	if jsonld != nil {
		if bytes, err := json.Marshal(jsonld); err == nil {
			page.JSONLD = template.JS(bytes)
		}
	}
	data := page
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	// Pages depend on the viewer: adult jokes are filtered by session cookie,
	// so shared caches must not store them.
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Robots-Tag", "index, follow, max-image-preview:large")
	// An 18+ joke stays reachable by its direct link but must not be indexed:
	// the age gate hides it from most visitors.
	if data.Robots == "noindex, nofollow" {
		w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	}
	_ = seoPageTemplate.Execute(w, data)
}

var homeSSRContent = template.Must(template.New("home-content").Parse(`<main style="max-width:1000px;margin:0 auto;padding:32px 22px;color:#eee;font:16px/1.7 system-ui,sans-serif"><header><span style="color:#f3cf82">✦ Галактика юмора</span></header><h1>Галактика юмора — русские шутки, каламбуры и стендап</h1><p>JokeGalaxy — сайт русских шуток с поиском по словам и смыслу, интерактивной картой кластеров и студией стендапа из личных историй.</p><p>Публикуйте шутки, ставьте оценки, собирайте избранное и ищите смешное по девяти темам. Читайте <a href="/rules">правила сообщества</a>.</p><h2>Кластеры шуток</h2><ul>{{range .Clusters}}<li><a href="/cluster/{{.Slug}}">{{.Name}}</a>{{with index $.Counts .Slug}} — {{.}} шуток{{end}}</li>{{end}}</ul><h2>Популярные теги</h2><ul>{{range .Tags}}<li><a href="{{.Path}}">#{{.Tag}}</a></li>{{else}}<li>Теги появятся вместе с первыми шутками.</li>{{end}}</ul><nav aria-label="Разделы"><a href="/jokes">Все шутки</a> · <a href="/rules">Правила сообщества</a> · <a href="/standup">Студия стендапа</a></nav></main>`))

func (s *Server) handleSSRJoke(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	id := parseID(r.PathValue("id"))
	allowAdult := s.canViewAdultJokes(r)
	joke, ok := s.getJoke(r.Context(), id)
	if !ok || !canViewJoke(joke, allowAdult) {
		http.NotFound(w, r)
		return
	}
	vector := vectorFromBytes(joke.Embedding)
	if vector == nil {
		s.mu.RLock()
		vector = append([]float32(nil), s.vectors[id]...)
		s.mu.RUnlock()
	}
	similar := s.nearestJokesWithAdult(vector, 4, joke.ID, allowAdult)
	var body strings.Builder
	_ = jokeSSRContent.Execute(&body, struct {
		Joke    Joke
		Similar []Joke
	}{joke, similar})
	title := joke.Text
	if index := strings.IndexByte(title, '\n'); index >= 0 {
		title = title[:index]
	}
	title = strings.TrimSpace(title)
	if len([]rune(title)) > 78 {
		title = string([]rune(title)[:75]) + "…"
	}
	title += " — шутка из Галактики юмора"
	description := strings.Join(strings.Fields(joke.Text), " ")
	if len([]rune(description)) > 155 {
		description = string([]rune(description)[:152]) + "…"
	}
	ld := map[string]any{
		"@context": "https://schema.org", "@type": "SocialMediaPosting", "name": title, "headline": title,
		"articleBody": joke.Text, "text": joke.Text, "keywords": strings.Join(joke.Triggers, ", "),
		"genre": joke.Cluster.Name, "url": s.cfg.SiteURL + "/joke/" + joke.ID,
		"datePublished": joke.CreatedAt.UTC().Format(time.RFC3339), "inLanguage": "ru",
		"author":               map[string]any{"@type": "Person", "name": joke.Author.Username, "url": s.cfg.SiteURL + "/user/" + url.PathEscape(joke.Author.ID)},
		"interactionStatistic": map[string]any{"@type": "InteractionCounter", "interactionType": "https://schema.org/LikeAction", "userInteractionCount": joke.LikesCount},
		"isPartOf":             map[string]any{"@id": s.cfg.SiteURL + "/#website"},
	}
	crumbs := [][2]string{{"Галактика юмора", "/"}, {"Все шутки", "/jokes"}, {joke.Cluster.Name, "/cluster/" + url.PathEscape(joke.Cluster.Slug)}, {"Шутка", "/joke/" + url.PathEscape(joke.ID)}}
	jokeRobots := "index, follow, max-image-preview:large"
	if joke.IsAdult {
		// An 18+ joke stays reachable by its direct link but must not be indexed:
		// the age gate hides it from most visitors.
		jokeRobots = "noindex, nofollow"
	}
	s.renderSEOWith(w, seoPageData{
		Title: title, Description: description, Canonical: s.cfg.SiteURL + "/joke/" + url.PathEscape(joke.ID),
		Image: s.cfg.SiteURL + "/og-default.png", Content: template.HTML(body.String()), Robots: jokeRobots,
	}, s.pageGraph(ld, crumbs))
}

var rulesSSRContent = template.Must(template.New("rules-content").Parse(`<main style="max-width:900px;margin:0 auto;padding:32px 22px;color:#eee;font:16px/1.7 system-ui,sans-serif"><header><a href="/" style="color:#f3cf82;text-decoration:none">✦ Галактика юмора</a></header><h1>Правила сообщества JokeGalaxy</h1><p>JokeGalaxy — открытая галактика юмора: шутки публикуют сами пользователи. Публикуя шутку, вы подтверждаете, что прочитали эти правила и соглашаетесь с ними.</p><h2>Что публиковать нельзя</h2><ul><li>Травля и угрозы: оскорбления и унижение конкретного человека или группы людей.</li><li>Персональные данные других людей: адреса, телефоны, документы и переписка без согласия.</li><li>Клевета: обвинения в преступлениях без публичных подтверждений.</li><li>Спам и реклама: ссылки на сторонние сервисы, накрутка и схемы заработка.</li><li>Чужие тексты: монологи и переводы без прав и указания автора.</li><li>Запрещённые материалы: призывы к насилию, инструкции по оружию и наркотикам, всё, что запрещено законом.</li></ul><h2>Пометка 18+</h2><p>Шутки на взрослые темы отмечайте при публикации как «18+ · для взрослых». Пометка скрывает шутку от пользователей младше 18 лет, чей возраст известен по дате рождения.</p><h2>Модерация и жалобы</h2><p>Администратор может отредактировать, снять пометку или удалить публикацию, которая нарушает правила. О нарушении сообщите на {{.Email}} и укажите ссылку или номер шутки.</p><h2>Авторские права</h2><p>Права на опубликованную шутку остаются у автора. Публикуя текст, вы разрешаете JokeGalaxy показывать его в ленте, поиске и на карте шуток. Точная копия уже опубликованного текста отклоняется автоматически.</p><p>Редакция от 27 ноября 2026 года. <a href="/offer">Публичная оферта</a> · <a href="/requisites">Реквизиты и контакты</a> · <a href="/">На главную</a></p></main>`))

// siteGraph is the site-wide schema.org description. Google reads it to build
// sitelinks and the search box in the knowledge panel; the SearchAction points
// at the real query format of the home page.
func (s *Server) siteGraph(language string) map[string]any {
	return map[string]any{
		"@context": "https://schema.org",
		"@type":    "WebSite",
		"@id":      s.cfg.SiteURL + "/#website",
		"name":     "Галактика юмора",
		"alternateName": "JokeGalaxy",
		"url":      s.cfg.SiteURL + "/",
		"inLanguage": language,
		"publisher": map[string]any{"@type": "Organization", "name": "Галактика юмора", "url": s.cfg.SiteURL + "/", "logo": map[string]any{"@type": "ImageObject", "url": s.cfg.SiteURL + "/icon-512.png"}},
		"potentialAction": map[string]any{
			"@type":       "SearchAction",
			"target":      map[string]any{"@type": "EntryPoint", "urlTemplate": s.cfg.SiteURL + "/?q={search_term_string}"},
			"query-input": "required name=search_term_string",
		},
	}
}

// breadcrumbGraph builds a BreadcrumbList for one page: home, section, page.
func (s *Server) breadcrumbGraph(crumbs [][2]string) map[string]any {
	items := make([]any, 0, len(crumbs))
	for index, crumb := range crumbs {
		items = append(items, map[string]any{"@type": "ListItem", "position": index + 1, "name": crumb[0], "item": s.cfg.SiteURL + crumb[1]})
	}
	return map[string]any{"@context": "https://schema.org", "@type": "BreadcrumbList", "itemListElement": items}
}

// pageGraph renders a page graph plus the site graph as @graph, so every
// document states once what the site is and how the page fits into it.
func (s *Server) pageGraph(page map[string]any, crumbs [][2]string) map[string]any {
	graph := []any{page}
	if len(crumbs) > 0 {
		graph = append(graph, s.breadcrumbGraph(crumbs))
	}
	return map[string]any{"@context": "https://schema.org", "@graph": graph}
}

// renderNotFound answers unknown routes with a real 404 and noindex so the
// crawler does not index an empty shell as a valid page.
func (s *Server) renderNotFound(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	w.WriteHeader(http.StatusNotFound)
	_ = seoPageTemplate.Execute(w, seoPageData{
		Title: "Страница не найдена — Галактика юмора", Description: "Такой страницы нет. Вернитесь в галактику шуток.",
		Canonical: s.cfg.SiteURL + "/", Image: s.cfg.SiteURL + "/og-default.png",
		Content: template.HTML(`<main style="max-width:900px;margin:0 auto;padding:40px;color:#eee;font:16px system-ui"><a href="/" style="color:#f3cf82;text-decoration:none">✦ Галактика юмора</a><h1>Страница не найдена</h1><p>Возможно, ссылка устарела. <a href="/jokes">Смотреть все шутки</a> или <a href="/">открыть галактику</a>.</p></main>`),
		Styles:  s.pageAssetsStylesOnly(), Verification: s.verificationTags(),
	})
}

func (s *Server) pageAssetsStylesOnly() template.HTML { styles, _ := s.pageAssets(); return styles }

func (s *Server) handleSSRRules(w http.ResponseWriter, r *http.Request) {
	email := os.Getenv("VITE_SELLER_EMAIL")
	if strings.TrimSpace(email) == "" {
		email = "указанный на странице реквизитов адрес"
	}
	var body strings.Builder
	_ = rulesSSRContent.Execute(&body, map[string]string{"Email": email})
	s.renderSEO(w, "Правила сообщества — Галактика юмора", "Что можно публиковать в JokeGalaxy: запреты на травлю, персональные данные и спам, пометка 18+, модерация, жалобы и авторские права.", "/rules", []byte(body.String()), s.pageGraph(map[string]any{"@type": "WebPage", "name": "Правила сообщества", "url": s.cfg.SiteURL + "/rules", "inLanguage": "ru", "dateModified": legalStaticLastmod, "isPartOf": map[string]any{"@id": s.cfg.SiteURL + "/#website"}}, [][2]string{{"Галактика юмора", "/"}, {"Правила сообщества", "/rules"}}))
}

func (s *Server) handleSSRJokes(w http.ResponseWriter, r *http.Request) {
	page := queryPage(r)
	items, hasMore := s.listJokesWithAdult(r.Context(), page, maxPublicJokePageLimit, "", "", "", "newest", false, 0, maxPublicJokePageLimit, s.canViewAdultJokes(r))
	total, _ := s.sitemapCounts(r)
	title := "Русские шутки и каламбуры"
	if page > 1 {
		title = fmt.Sprintf("%s — страница %d", title, page)
	}
	description := "Свежие русские шутки, каламбуры и наблюдения из Галактики юмора. Читайте подборку, открывайте темы и ищите смешное по смыслу."
	data := map[string]any{"Title": "Все шутки", "Description": description, "Intro": fmt.Sprintf("В коллекции %d шуток. Порядок — от новых к старым.", total), "Jokes": items, "Page": page, "Next": 0, "Previous": 0}
	if hasMore {
		data["Next"] = page + 1
	}
	if page > 1 {
		data["Previous"] = page - 1
	}
	var body strings.Builder
	_ = collectionSSRContent.Execute(&body, data)
	path := "/jokes"
	if page > 1 {
		path = "/jokes?page=" + strconv.Itoa(page)
	}
	s.renderSEO(w, title+" — Галактика юмора", description, path, []byte(body.String()), s.pageGraph(map[string]any{"@type": "CollectionPage", "name": title, "url": s.cfg.SiteURL + path, "isPartOf": map[string]any{"@id": s.cfg.SiteURL + "/#website"}}, [][2]string{{"Галактика юмора", "/"}, {"Все шутки", "/jokes"}}))
}

func (s *Server) handleSSRCluster(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	var cluster Cluster
	for _, candidate := range s.clusterList() {
		if candidate.Slug == slug {
			cluster = candidate
			break
		}
	}
	if cluster.Slug == "" {
		http.NotFound(w, r)
		return
	}
	page := queryPage(r)
	items, hasMore := s.listJokesWithAdult(r.Context(), page, 20, slug, "", "", "newest", false, 0, maxPublicJokePageLimit, s.canViewAdultJokes(r))
	next, previous := 0, 0
	if hasMore {
		next = page + 1
	}
	if page > 1 {
		previous = page - 1
	}
	data := map[string]any{"Title": cluster.Name, "Description": "Русские шутки, каламбуры и наблюдения на тему «" + cluster.Name + "».", "Intro": cluster.Description, "Jokes": items, "Page": page, "Next": next, "Previous": previous}
	var body strings.Builder
	_ = collectionSSRContent.Execute(&body, data)
	path := "/cluster/" + url.PathEscape(slug)
	// Canonical always points to the first page: page=2 is the same collection.
	s.renderSEO(w, cluster.Name+" — русские шутки и каламбуры", data["Description"].(string), path, []byte(body.String()), s.pageGraph(map[string]any{"@type": "CollectionPage", "name": cluster.Name, "description": cluster.Description, "url": s.cfg.SiteURL + path, "isPartOf": map[string]any{"@id": s.cfg.SiteURL + "/#website"}}, [][2]string{{"Галактика юмора", "/"}, {cluster.Name, path}}))
}

func (s *Server) handleSSRTag(w http.ResponseWriter, r *http.Request) {
	tag := r.PathValue("tag")
	if strings.TrimSpace(tag) == "" {
		http.NotFound(w, r)
		return
	}
	page := queryPage(r)
	items, hasMore := s.listJokesWithAdult(r.Context(), page, 20, "", tag, "", "newest", false, 0, maxPublicJokePageLimit, s.canViewAdultJokes(r))
	next, previous := 0, 0
	if hasMore {
		next = page + 1
	}
	if page > 1 {
		previous = page - 1
	}
	description := "Русские шутки по смысловому тегу «" + tag + "». Найдите каламбуры, истории и наблюдения на эту тему."
	title := "Шутки по тегу «" + tag + "»"
	data := map[string]any{"Title": title, "Description": description, "Intro": "Тег объединяет шутки с похожими смысловыми триггерами.", "Jokes": items, "Page": page, "Next": next, "Previous": previous}
	var body strings.Builder
	_ = collectionSSRContent.Execute(&body, data)
	path := "/tag/" + url.PathEscape(tag)
	s.renderSEO(w, title+" — Галактика юмора", description, path, []byte(body.String()), s.pageGraph(map[string]any{"@type": "CollectionPage", "name": title, "description": description, "url": s.cfg.SiteURL + path, "isPartOf": map[string]any{"@id": s.cfg.SiteURL + "/#website"}}, [][2]string{{"Галактика юмора", "/"}, {"Все шутки", "/jokes"}, {title, path}}))
}

func (s *Server) handleSSRUser(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	user, ok := s.getPublicUser(r.Context(), id)
	if !ok {
		http.NotFound(w, r)
		return
	}
	items, _ := s.listJokesWithAdult(r.Context(), 1, 100, "", "", id, "newest", false, 0, maxPublicJokePageLimit, s.canViewAdultJokes(r))
	likes := 0
	for _, joke := range items {
		likes += joke.LikesCount
	}
	joined := russianMonth(user.CreatedAt)
	data := map[string]any{"User": user, "Jokes": items, "Count": len(items), "Likes": likes, "Joined": joined}
	var body strings.Builder
	_ = profileSSRContent.Execute(&body, data)
	title := user.Username + " — профиль в Галактике юмора"
	description := user.Bio
	if description == "" {
		description = user.Username + " публикует русские шутки, каламбуры и истории в Галактике юмора."
	}
	path := "/user/" + url.PathEscape(id)
	s.renderSEO(w, title, description, path, []byte(body.String()), s.pageGraph(map[string]any{"@type": "ProfilePage", "mainEntity": map[string]any{"@type": "Person", "name": user.Username, "description": user.Bio, "url": s.cfg.SiteURL + path}, "isPartOf": map[string]any{"@id": s.cfg.SiteURL + "/#website"}}, [][2]string{{"Галактика юмора", "/"}, {user.Username, path}}))
}

func (s *Server) getPublicUser(ctx context.Context, rawID string) (User, bool) {
	if s.db != nil {
		var user User
		var birthDate sql.NullTime
		err := s.db.QueryRowContext(ctx, `SELECT id,COALESCE(yandex_id,''),email,username,avatar_url,bio,role,standup_credits,onboarding_completed,birth_date,created_at FROM users WHERE id::text=$1`, rawID).Scan(&user.ID, &user.YandexID, &user.Email, &user.Username, &user.AvatarURL, &user.Bio, &user.Role, &user.StandupCredits, &user.OnboardingCompleted, &birthDate, &user.CreatedAt)
		if err == nil {
			user.BirthDate = birthDateFromSQL(birthDate)
			return user.withComputedAge(time.Now().UTC()), true
		}
		return User{}, false
	}
	id := parseID(rawID)
	s.mu.RLock()
	defer s.mu.RUnlock()
	user, ok := s.users[id]
	if !ok {
		return User{}, false
	}
	return user.withComputedAge(time.Now().UTC()), true
}

func russianMonth(value time.Time) string {
	months := [...]string{"январь", "февраль", "март", "апрель", "май", "июнь", "июль", "август", "сентябрь", "октябрь", "ноябрь", "декабрь"}
	return months[int(value.Month())-1] + " " + strconv.Itoa(value.Year())
}

func queryPage(r *http.Request) int {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		return 1
	}
	if page > 100000 {
		return 100000
	}
	return page
}
func pageQuery(page int) string {
	if page <= 1 {
		return ""
	}
	return "?page=" + strconv.Itoa(page)
}

type sitemapURL struct {
	Location     string `xml:"loc"`
	LastModified string `xml:"lastmod,omitempty"`
	ChangeFreq   string `xml:"changefreq,omitempty"`
}
type sitemapDocument struct {
	XMLName xml.Name     `xml:"urlset"`
	XMLNS   string       `xml:"xmlns,attr"`
	URLs    []sitemapURL `xml:"url"`
}

// sitemapPageSize keeps every child sitemap far below the 50 000 URL limit.
const sitemapPageSize = 20000

type sitemapDocumentIndex struct {
	XMLName  xml.Name            `xml:"sitemapindex"`
	XMLNS    string              `xml:"xmlns,attr"`
	Sitemaps []sitemapIndexEntry `xml:"sitemap"`
}

type sitemapIndexEntry struct {
	Location     string `xml:"loc"`
	LastModified string `xml:"lastmod,omitempty"`
}

// handleSitemap serves /sitemap.xml as an index of sitemaps so the list of
// jokes, tags and authors can grow past the per-file limits of search engines.
func (s *Server) handleSitemap(w http.ResponseWriter, r *http.Request) {
	jokes, users := s.sitemapCounts(r)
	tags := len(s.popularTagList(1000000))
	children := []sitemapIndexEntry{{Location: s.cfg.SiteURL + "/sitemap-static.xml", LastModified: legalStaticLastmod}}
	// Child maps carry lastmod per URL, so the index stays undated for them:
	// "today" on every request would tell crawlers that nothing ever changes.
	appendParts := func(name string, total int) {
		for part := 1; part <= (total+sitemapPageSize-1)/sitemapPageSize || part == 1; part++ {
			children = append(children, sitemapIndexEntry{Location: fmt.Sprintf("%s/sitemap-%s-%d.xml", s.cfg.SiteURL, name, part)})
			if part*sitemapPageSize >= total {
				break
			}
		}
	}
	appendParts("jokes", jokes)
	appendParts("users", users)
	appendParts("tags", tags)
	encoded, err := xml.MarshalIndent(sitemapDocumentIndex{XMLNS: "https://www.sitemaps.org/schemas/sitemap/0.9", Sitemaps: children}, "", "  ")
	if err != nil {
		http.Error(w, "Не удалось создать карту сайта.", http.StatusInternalServerError)
		return
	}
	writeSitemap(w, append([]byte(xml.Header), encoded...))
}

func (s *Server) sitemapCounts(r *http.Request) (jokes, users int) {
	if s.db != nil {
		_ = s.db.QueryRowContext(r.Context(), `SELECT count(*) FROM jokes WHERE is_adult=FALSE`).Scan(&jokes)
		_ = s.db.QueryRowContext(r.Context(), `SELECT count(*) FROM users`).Scan(&users)
		return jokes, users
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, joke := range s.jokes {
		if !joke.IsAdult {
			jokes++
		}
	}
	return jokes, len(s.users)
}

func writeSitemap(w http.ResponseWriter, body []byte) {
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")
	_, _ = w.Write(body)
}

func sitemapPart(part, total int) (start, end int) {
	if part < 1 {
		part = 1
	}
	start = (part - 1) * sitemapPageSize
	if start > total {
		start = total
	}
	end = start + sitemapPageSize
	if end > total {
		end = total
	}
	return start, end
}

// handleSitemapChild serves /sitemap-static.xml, /sitemap-jokes-N.xml,
// /sitemap-users-N.xml and /sitemap-tags-N.xml.
func (s *Server) handleSitemapChild(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/sitemap-"), ".xml")
	kind, rawPart, hasPart := strings.Cut(name, "-")
	part := 1
	if hasPart {
		parsed, err := strconv.Atoi(rawPart)
		if err != nil || parsed < 1 || parsed > 1000000 {
			http.NotFound(w, r)
			return
		}
		part = parsed
	}
	today := time.Now().UTC().Format("2006-01-02")
	items := make([]sitemapURL, 0, 256)
	add := func(path, modified string) {
		items = append(items, sitemapURL{Location: s.cfg.SiteURL + path, LastModified: modified})
	}

	switch kind {
	case "static":
		if hasPart {
			http.NotFound(w, r)
			return
		}
		add("/", today)
		add("/jokes", today)
		add("/rules", legalStaticLastmod)
		for _, path := range legalStaticURLs() {
			add(path, legalStaticLastmod)
		}
		for _, cluster := range s.clusterList() {
			add("/cluster/"+url.PathEscape(cluster.Slug), today)
		}
	case "jokes":
		if s.db != nil {
			rows, err := s.db.QueryContext(r.Context(), `SELECT id,created_at FROM jokes WHERE is_adult=FALSE ORDER BY id LIMIT $1 OFFSET $2`, sitemapPageSize, (part-1)*sitemapPageSize)
			if err == nil {
				for rows.Next() {
					var id int64
					var created time.Time
					if rows.Scan(&id, &created) == nil {
						add("/joke/"+strconv.FormatInt(id, 10), created.UTC().Format("2006-01-02"))
					}
				}
				rows.Close()
			}
		} else {
			type entry struct{ path, modified string }
			entries := make([]entry, 0, len(s.jokes))
			s.mu.RLock()
			for id, joke := range s.jokes {
				if !joke.IsAdult {
					entries = append(entries, entry{"/joke/" + strconv.FormatInt(id, 10), joke.CreatedAt.UTC().Format("2006-01-02")})
				}
			}
			s.mu.RUnlock()
			sort.Slice(entries, func(i, j int) bool { return entries[i].path < entries[j].path })
			start, end := sitemapPart(part, len(entries))
			for _, item := range entries[start:end] {
				add(item.path, item.modified)
			}
		}
	case "users":
		if s.db != nil {
			rows, err := s.db.QueryContext(r.Context(), `SELECT id,created_at FROM users ORDER BY id LIMIT $1 OFFSET $2`, sitemapPageSize, (part-1)*sitemapPageSize)
			if err == nil {
				for rows.Next() {
					var id int64
					var created time.Time
					if rows.Scan(&id, &created) == nil {
						add("/user/"+strconv.FormatInt(id, 10), created.UTC().Format("2006-01-02"))
					}
				}
				rows.Close()
			}
		} else {
			type entry struct{ path, modified string }
			entries := make([]entry, 0, len(s.users))
			s.mu.RLock()
			for id, user := range s.users {
				entries = append(entries, entry{"/user/" + strconv.FormatInt(id, 10), user.CreatedAt.UTC().Format("2006-01-02")})
			}
			s.mu.RUnlock()
			sort.Slice(entries, func(i, j int) bool { return entries[i].path < entries[j].path })
			start, end := sitemapPart(part, len(entries))
			for _, item := range entries[start:end] {
				add(item.path, item.modified)
			}
		}
	case "tags":
		tags := s.popularTagList(1000000)
		sort.Strings(tags)
		start, end := sitemapPart(part, len(tags))
		// A tag page changes when a joke with this tag is published, so the
		// newest publication date is the honest lastmod instead of "today".
		modified := s.newestTagDates()
		for _, tag := range tags[start:end] {
			date := today
			if value, ok := modified[tag]; ok {
				date = value
			}
			add("/tag/"+url.PathEscape(tag), date)
		}
	default:
		http.NotFound(w, r)
		return
	}
	encoded, err := xml.MarshalIndent(sitemapDocument{XMLNS: "https://www.sitemaps.org/schemas/sitemap/0.9", URLs: items}, "", "  ")
	if err != nil {
		http.Error(w, "Не удалось создать карту сайта.", http.StatusInternalServerError)
		return
	}
	writeSitemap(w, append([]byte(xml.Header), encoded...))
}

// newestTagDates maps every tag to the creation date of its newest public joke.
func (s *Server) newestTagDates() map[string]string {
	dates := map[string]string{}
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, joke := range s.jokes {
		if joke.IsAdult {
			continue
		}
		day := joke.CreatedAt.UTC().Format("2006-01-02")
		for _, tag := range joke.Triggers {
			if current, ok := dates[tag]; !ok || day > current {
				dates[tag] = day
			}
		}
	}
	return dates
}

func (s *Server) popularTagList(limit int) []string {
	counts := map[string]int{}
	s.mu.RLock()
	for _, joke := range s.jokes {
		if joke.IsAdult {
			continue
		}
		for _, tag := range joke.Triggers {
			counts[tag]++
		}
	}
	s.mu.RUnlock()
	tags := make([]string, 0, len(counts))
	for tag := range counts {
		tags = append(tags, tag)
	}
	// A modest deterministic cap prevents a pathological tag list in the sitemap.
	if len(tags) > limit {
		tags = tags[:limit]
	}
	return tags
}

func (s *Server) handleRobots(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	// "Disallow: /*?" keeps crawl budget for real pages: query URLs are search
	// views of the same collection, and Google indexes them as duplicates.
	_, _ = w.Write([]byte("User-agent: *\nAllow: /\nDisallow: /api/\nDisallow: /auth/\nDisallow: /admin\nDisallow: /*?\nSitemap: " + s.cfg.SiteURL + "/sitemap.xml\n"))
}
