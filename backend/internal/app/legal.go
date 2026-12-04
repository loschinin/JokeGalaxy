package app

import (
	"encoding/json"
	"html"
	"html/template"
	"net/http"
	"os"
	"strings"
)

// legalStaticLastmod is the last day the seller-facing documents changed. It is
// a code constant on purpose: a fixed date tells crawlers the truth, while
// time.Now() in a sitemap marks every URL as fresh on every deploy and teaches
// search engines to ignore lastmod completely.
const legalStaticLastmod = "2026-11-27"

// productPackages holds the paid generations sold in the standup studio. The
// prices live here and in frontend/src/LegalPages.tsx; change both together.
var productPackages = []struct {
	Amount int
	Price  int
	Label  string
}{
	{50, 50, "На пробу"},
	{100, 80, "Больше генераций"},
	{200, 140, "Для регулярных выходов"},
}

// sellerInfo carries the public seller details shown on /payments, /offer and
// /requisites. The values come from the same VITE_SELLER_* variables that Vite
// bakes into the frontend bundle, so the server-rendered pages and the React
// pages always show identical data without a second source of truth.
type sellerInfo struct {
	Name  string
	INN   string
	Email string
}

func currentSeller() sellerInfo {
	// Read the plain names first so the backend can be configured without the
	// VITE_ prefix; fall back to the frontend names used by the deploy workflow.
	read := func(plain, vite string) string {
		if value := strings.TrimSpace(os.Getenv(plain)); value != "" {
			return value
		}
		return strings.TrimSpace(os.Getenv(vite))
	}
	return sellerInfo{
		Name:  read("SELLER_NAME", "VITE_SELLER_NAME"),
		INN:   read("SELLER_INN", "VITE_SELLER_INN"),
		Email: read("SELLER_EMAIL", "VITE_SELLER_EMAIL"),
	}
}

// sellerContactHTML renders the contact line, with a mailto link when the email
// is configured. Callers insert the result with template.HTML.
func (s sellerInfo) sellerContactHTML() template.HTML {
	if s.Email != "" {
		return template.HTML(`<a href="mailto:` + html.EscapeString(s.Email) + `">` + html.EscapeString(s.Email) + `</a>`)
	}
	return template.HTML("указанный на странице реквизитов адрес")
}

func (s sellerInfo) nameOrPlaceholder() string {
	if s.Name != "" {
		return s.Name
	}
	return "Данные исполнителя не настроены"
}

func (s sellerInfo) innOrPlaceholder() string {
	if s.INN != "" {
		return s.INN
	}
	return "Не указан"
}

var legalStaticTemplate = template.Must(template.New("legal-static").Parse(`<main class="legal-page legal-page-static" style="max-width:920px;margin:0 auto;padding:32px 22px;color:#eee;font:16px/1.7 system-ui,sans-serif">
<header><a href="/" style="color:#f3cf82;text-decoration:none">✦ Галактика юмора</a></header>
<h1>{{.Title}}</h1>
<p>{{.Lead}}</p>
{{.Body}}
<nav aria-label="Документы и оплата" style="margin-top:28px"><a href="/payments">Тарифы</a> · <a href="/offer">Публичная оферта</a> · <a href="/requisites">Реквизиты и контакты</a> · <a href="/rules">Правила сообщества</a> · <a href="/">На главную</a></nav>
</main>`))

var paymentsBodyTemplate = template.Must(template.New("payments-body").Parse(`
<h2>Разовые пакеты генераций</h2>
<p>Одна генерация — один запрос на создание стендап-монолога. Подписок и автоматического продления нет.</p>
<ul>{{range .Packages}}<li>Пакет из {{.Amount}} генераций — {{.Price}} ₽ ({{.Label}}).</li>{{end}}</ul>
<p>Новые аккаунты получают 50 бесплатных генераций. Платные пакеты приобретаются отдельно.</p>
<h2>Как получить генерации</h2>
<ol>
<li>Войдите в JokeGalaxy через Яндекс ID и выберите пакет в Студии стендапа.</li>
<li>Оплатите заказ на защищённой странице ЮKassa; укажите email для электронного чека.</li>
<li>После подтверждения оплаты генерации автоматически поступят на баланс аккаунта, с которого оформлен заказ.</li>
<li>Откройте Студию стендапа и создайте монолог: одна генерация списывается за один запрос.</li>
</ol>
<p>Это цифровая услуга: физические товары и доставка не предусмотрены. Для использования нужен аккаунт JokeGalaxy и подключение к интернету. Стоимость указана в рублях, оплата разовая.</p>
<h2>Возврат</h2>
<p>Вернём полную сумму, уплаченную за пакет, если приобретённые генерации не использованы, если пакет использован частично или если оплата прошла, но генерации не были начислены. Напишите на {{.Contact}} и укажите email аккаунта, дату и сумму платежа; данные банковской карты отправлять не нужно. Подробные условия — в <a href="/offer">публичной оферте</a>.</p>`))

var offerBodyTemplate = template.Must(template.New("offer-body").Parse(`
<h2>1. Исполнитель и предмет оферты</h2>
<p>Исполнитель — {{.SellerName}}, плательщик налога на профессиональный доход (самозанятый), ИНН {{.SellerINN}}. Исполнитель предоставляет через сайт <a href="https://jokegalaxy.ru">jokegalaxy.ru</a> доступ к цифровой услуге создания текстовых стендап-монологов.</p>
<p>Покупатель приобретает пакет генераций для аккаунта JokeGalaxy. Одна генерация — один запрос на создание монолога.</p>
<h2>2. Пакеты и стоимость</h2>
<ul>{{range .Packages}}<li>Пакет из {{.Amount}} генераций — {{.Price}} ₽.</li>{{end}}</ul>
<p>Стоимость указана в рублях. Платёж разовый; подписки и автоматического списания средств нет. Оплата проходит через ЮKassa.</p>
<h2>3. Порядок получения услуги</h2>
<p>Для заказа покупатель входит в аккаунт JokeGalaxy через Яндекс ID, выбирает пакет и оплачивает его. Для электронного чека при оформлении указывается email.</p>
<p>После подтверждения успешного платежа генерации зачисляются на баланс аккаунта, из которого был оформлен заказ. Физическая доставка не производится. Для создания монолога покупатель расходует одну генерацию за один запрос.</p>
<h2>4. Возврат оплаты</h2>
<p>Исполнитель возвращает полную сумму, уплаченную за пакет, если генерации не использованы, если пакет использован частично, либо если оплата прошла, но генерации не были зачислены на баланс.</p>
<p>Для обращения по возврату напишите на {{.Contact}}. Укажите email аккаунта, дату и сумму платежа и идентификатор платежа, если он доступен. Не отправляйте данные банковской карты.</p>
<h2>5. Принятие условий</h2>
<p>Оплачивая пакет генераций на сайте, покупатель подтверждает, что ознакомился с этой офертой и принимает её условия. Оферта относится к цифровой услуге JokeGalaxy и не предусматривает передачу физических товаров.</p>
<h2>6. Контакты и реквизиты исполнителя</h2>
<p>{{.SellerName}}, плательщик НПД (самозанятый), ИНН {{.SellerINN}}. Email для вопросов по заказам и возвратам: {{.Contact}}.</p>
<p>Полные реквизиты доступны на странице <a href="/requisites">«Реквизиты и контакты»</a>. Редакция оферты от 27 ноября 2026 года.</p>`))

var requisitesBodyTemplate = template.Must(template.New("requisites-body").Parse(`
<h2>Сведения об исполнителе</h2>
<dl>
<div><dt>ФИО</dt><dd>{{.SellerName}}</dd></div>
<div><dt>Статус</dt><dd>Физическое лицо — плательщик налога на профессиональный доход (самозанятый)</dd></div>
<div><dt>ИНН</dt><dd>{{.SellerINN}}</dd></div>
<div><dt>Электронная почта</dt><dd>{{.Contact}}</dd></div>
<div><dt>Сайт</dt><dd><a href="https://jokegalaxy.ru">https://jokegalaxy.ru</a></dd></div>
<div><dt>Услуга</dt><dd>Платные пакеты цифровых генераций текстовых стендап-монологов в JokeGalaxy</dd></div>
</dl>
<p>По вопросам оплаты, зачисления генераций и возврата средств напишите на указанный email. В письме укажите email аккаунта и данные платежа; не отправляйте данные банковской карты.</p>`))

// legalStaticPage describes one server-rendered seller document. The same text
// also ships in the React bundle for client-side navigation, so search engines
// and visitors without JavaScript see the document instead of an empty shell.
type legalStaticPage struct {
	Title       string
	Description string
	Path        string
	H1          string
	Lead        string
	Body        template.HTML
}

// sellerConfigScript hands the seller details to the React bundle, so the page
// a visitor sees after mounting shows exactly the same data as the HTML a
// crawler reads. The values are public by design: they are printed on the page.
func sellerConfigScript(seller sellerInfo) template.HTML {
	encoded, err := json.Marshal(map[string]string{"name": seller.Name, "inn": seller.INN, "email": seller.Email})
	if err != nil {
		return ""
	}
	return template.HTML(`<script type="application/json" id="seller-config">` + string(encoded) + `</script>`)
}

func (s *Server) renderLegalStaticPage(w http.ResponseWriter, page legalStaticPage, jsonldType string) {
	var body strings.Builder
	_ = legalStaticTemplate.Execute(&body, map[string]any{"Title": page.H1, "Lead": page.Lead, "Body": page.Body})
	jsonld := map[string]any{
		"@type": jsonldType, "name": page.H1, "url": s.cfg.SiteURL + page.Path, "inLanguage": "ru",
		"dateModified": legalStaticLastmod, "isPartOf": map[string]any{"@id": s.cfg.SiteURL + "/#website"},
	}
	graph := s.pageGraph(jsonld, [][2]string{{"Галактика юмора", "/"}, {page.H1, page.Path}})
	s.renderSEOWithConfig(w, page.Title, page.Description, page.Path, []byte(body.String()), graph, sellerConfigScript(currentSeller()))
}

// renderSEOWithConfig is renderSEO plus an extra JSON block in the document.
func (s *Server) renderSEOWithConfig(w http.ResponseWriter, title, description, path string, content []byte, jsonld any, config template.HTML) {
	var body template.HTML
	if len(content) == 0 {
		body = template.HTML(`<main style="max-width:900px;margin:0 auto;padding:40px;color:#eee;font:16px system-ui"><a href="/">✦ Галактика юмора</a><h1>Материал временно недоступен</h1><p>Попробуйте обновить страницу чуть позже.</p></main>`)
	} else {
		body = template.HTML(content)
	}
	styles, scripts := s.pageAssets()
	var structured template.JS
	if jsonld != nil {
		if bytes, err := json.Marshal(jsonld); err == nil {
			structured = template.JS(bytes)
		}
	}
	data := seoPageData{Title: title, Description: description, Canonical: s.cfg.SiteURL + path, Image: s.cfg.SiteURL + "/og-default.png", Content: body, Styles: styles, Scripts: scripts, JSONLD: structured, Verification: s.verificationTags(), Config: config}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Robots-Tag", "index, follow, max-image-preview:large")
	_ = seoPageTemplate.Execute(w, data)
}

func (s *Server) legalPaymentsPage() legalStaticPage {
	seller := currentSeller()
	var body strings.Builder
	_ = paymentsBodyTemplate.Execute(&body, map[string]any{"Packages": productPackages, "Contact": seller.sellerContactHTML()})
	return legalStaticPage{
		Title:       "Тарифы и оплата — Галактика юмора",
		Description: "Тарифы и порядок получения цифровых генераций стендапа в JokeGalaxy: разовые пакеты, оплата через ЮKassa, зачисление на баланс и возврат.",
		Path:        "/payments",
		H1:          "Тарифы и генерации",
		Lead:        "Разовые пакеты цифровых генераций для создания стендап-монологов в JokeGalaxy. Подписки и автоматического продления нет.",
		Body:        template.HTML(body.String()),
	}
}

func (s *Server) legalOfferPage() legalStaticPage {
	seller := currentSeller()
	var body strings.Builder
	_ = offerBodyTemplate.Execute(&body, map[string]any{
		"Packages": productPackages, "Contact": seller.sellerContactHTML(),
		"SellerName": seller.nameOrPlaceholder(), "SellerINN": seller.innOrPlaceholder(),
	})
	return legalStaticPage{
		Title:       "Публичная оферта — Галактика юмора",
		Description: "Условия покупки цифровых генераций для Студии стендапа JokeGalaxy: пакеты и стоимость, порядок оказания услуги, возврат и контакты исполнителя.",
		Path:        "/offer",
		H1:          "Публичная оферта",
		Lead:        "Условия покупки цифровых генераций для Студии стендапа JokeGalaxy.",
		Body:        template.HTML(body.String()),
	}
}

func (s *Server) legalRequisitesPage() legalStaticPage {
	seller := currentSeller()
	var body strings.Builder
	_ = requisitesBodyTemplate.Execute(&body, map[string]any{
		"Contact": seller.sellerContactHTML(), "SellerName": seller.nameOrPlaceholder(), "SellerINN": seller.innOrPlaceholder(),
	})
	return legalStaticPage{
		Title:       "Реквизиты и контакты — Галактика юмора",
		Description: "Реквизиты исполнителя и контакты поддержки JokeGalaxy: ФИО, ИНН, статус самозанятого, email для вопросов по оплате и возвратам.",
		Path:        "/requisites",
		H1:          "Реквизиты и контакты",
		Lead:        "Информация об исполнителе цифровой услуги JokeGalaxy.",
		Body:        template.HTML(body.String()),
	}
}

func (s *Server) handleSSRPayments(w http.ResponseWriter, r *http.Request) {
	s.renderLegalStaticPage(w, s.legalPaymentsPage(), "WebPage")
}

func (s *Server) handleSSROffer(w http.ResponseWriter, r *http.Request) {
	s.renderLegalStaticPage(w, s.legalOfferPage(), "WebPage")
}

func (s *Server) handleSSRRequisites(w http.ResponseWriter, r *http.Request) {
	s.renderLegalStaticPage(w, s.legalRequisitesPage(), "WebPage")
}

// legalStaticURLs lists the seller documents for the sitemap in a stable order.
func legalStaticURLs() []string {
	return []string{"/payments", "/offer", "/requisites"}
}
