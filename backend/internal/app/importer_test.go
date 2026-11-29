package app

import (
	"context"
	"strings"
	"testing"
)

func TestParseCSVJokesMapsNamedClusterColumn(t *testing.T) {
	rows := [][]string{
		{"\ufeffcluster", "text", "id", "triggers"},
		{"it", "Собеседование с багом", "source-42", "код|собеседование"},
	}

	items, err := parseCSVJokes(rows)
	if err != nil {
		t.Fatalf("parseCSVJokes() error = %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("parsed item count = %d, want 1", len(items))
	}
	item := items[0]
	if item.cluster != "it" || item.text != "Собеседование с багом" || item.sourceID != "source-42" {
		t.Fatalf("parsed item = %#v, want cluster it, mapped text, and source id", item)
	}
	if len(item.triggers) != 2 || item.triggers[0] != "код" || item.triggers[1] != "собеседование" {
		t.Fatalf("parsed triggers = %#v, want both CSV triggers", item.triggers)
	}
}

func TestParseCSVJokesSupportsDocumentedColumnOrderWithoutHeader(t *testing.T) {
	items, err := parseCSVJokes([][]string{{"17", "Шутка без заголовка", "тема|панчлайн", "puns"}})
	if err != nil {
		t.Fatalf("parseCSVJokes() error = %v", err)
	}
	if len(items) != 1 || items[0].sourceID != "17" || items[0].cluster != "puns" {
		t.Fatalf("parsed items = %#v, want the documented id;text;triggers;cluster order", items)
	}
}

func TestParseCSVJokesRejectsRecognizedHeaderWithoutClusterColumn(t *testing.T) {
	_, err := parseCSVJokes([][]string{{"id", "text", "triggers"}, {"1", "Шутка", "панчлайн"}})
	if err == nil {
		t.Fatal("parseCSVJokes() error = nil, want missing cluster column to be reported")
	}
}

func TestCSVImportSkipsOnlyExactTextAndKeepsSimilarJokesVisible(t *testing.T) {
	server := newSearchTestServer(t)
	server.cacheJoke(Joke{ID: "1", Text: "Шутка про дождь и зонтик.", Cluster: server.clusters["puns"]})
	server.mu.Lock()
	server.imports["csv-test"] = &ImportStatus{ID: "csv-test", Status: "queued", TotalRows: 2}
	server.mu.Unlock()

	triggers := []string{"дождь", "зонтик", "шутка"}
	server.processCSVImport(context.Background(), "csv-test", User{ID: 7, Username: "Администратор"}, []csvJoke{
		{text: "Шутка про дождь и зонтик.", triggers: triggers, cluster: "puns"},
		{text: "Шутка про дождь и зонтик!", triggers: triggers, cluster: "puns"},
	})

	server.mu.RLock()
	jokes := len(server.jokes)
	imported, importedOK := server.jokes[2]
	status := server.imports["csv-test"]
	server.mu.RUnlock()
	if jokes != 2 || !importedOK || imported.Text != "Шутка про дождь и зонтик!" {
		t.Fatalf("imported joke state = count %d, joke %#v; want similar text saved", jokes, imported)
	}
	if status == nil || status.Processed != 2 || !strings.Contains(status.Error, "Пропущено строк с полностью совпадающим текстом: 1") {
		t.Fatalf("CSV import status = %#v, want one exact duplicate skipped and both rows processed", status)
	}
}

func TestResolveClusterSlugAcceptsCSVSlugAndDisplayName(t *testing.T) {
	clusters := []Cluster{
		{Slug: "it", Name: "IT и программисты"},
		{Slug: "puns", Name: "Каламбуры и игра слов"},
	}
	for raw, want := range map[string]string{
		"it":                "it",
		"IT и программисты": "it",
		"  каламбуры и игра слов  ": "puns",
	} {
		if slug := resolveClusterSlug(raw, clusters); slug != want {
			t.Errorf("resolveClusterSlug(%q) = %q, want %q", raw, slug, want)
		}
	}
	if slug := resolveClusterSlug("unknown", clusters); slug != "" {
		t.Errorf("resolveClusterSlug(unknown) = %q, want empty for the caller's fallback handling", slug)
	}
}
