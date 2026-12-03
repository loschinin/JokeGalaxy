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
	if item.isAdult {
		t.Fatal("isAdult = true, want false when the optional column is absent")
	}
}

func TestParseCSVJokesReadsOptionalAdultColumnInAnyOrder(t *testing.T) {
	rows := [][]string{
		{"is_adult", "cluster", "text", "id", "triggers"},
		{"true", "puns", "Шутка 18+", "source-1", "тема|панчлайн"},
		{"false", "it", "Обычная шутка", "source-2", "код|тест"},
		{"", "puns", "Шутка с пустой меткой", "source-3", "тема|слово"},
	}

	items, err := parseCSVJokes(rows)
	if err != nil {
		t.Fatalf("parseCSVJokes() error = %v", err)
	}
	if len(items) != 3 {
		t.Fatalf("parsed item count = %d, want 3", len(items))
	}
	if !items[0].isAdult || items[1].isAdult || items[2].isAdult {
		t.Fatalf("adult flags = [%t %t %t], want [true false false]", items[0].isAdult, items[1].isAdult, items[2].isAdult)
	}
}

func TestParseCSVJokesDefaultsAdultFlagWhenColumnIsAbsent(t *testing.T) {
	for _, rows := range [][][]string{
		{{"id", "text", "triggers", "cluster"}, {"1", "Обычная шутка", "тема|панчлайн", "puns"}},
		{{"1", "Шутка без заголовка", "тема|панчлайн", "puns"}},
	} {
		items, err := parseCSVJokes(rows)
		if err != nil {
			t.Fatalf("parseCSVJokes() error = %v", err)
		}
		if len(items) != 1 || items[0].isAdult {
			t.Fatalf("parsed items = %#v, want one non-adult joke when the column is absent", items)
		}
	}
}

func TestParseCSVJokesRejectsInvalidAdultFlag(t *testing.T) {
	_, err := parseCSVJokes([][]string{
		{"id", "text", "triggers", "cluster", "is_adult"},
		{"1", "Шутка", "тема|панчлайн", "puns", "maybe"},
	})
	if err == nil || !strings.Contains(err.Error(), "Строка 2") {
		t.Fatalf("parseCSVJokes() error = %v, want an invalid is_adult value at row 2", err)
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

	items, err := parseCSVJokes([][]string{
		{"id", "text", "triggers", "cluster", "is_adult"},
		{"source-1", "Шутка про дождь и зонтик.", "дождь|зонтик|шутка", "puns", "false"},
		{"source-2", "Шутка про дождь и зонтик!", "дождь|зонтик|шутка", "puns", "true"},
	})
	if err != nil {
		t.Fatalf("parseCSVJokes() error = %v", err)
	}
	server.processCSVImport(context.Background(), "csv-test", User{ID: 7, Username: "Администратор"}, items)

	server.mu.RLock()
	jokes := len(server.jokes)
	imported, importedOK := server.jokes[2]
	status := server.imports["csv-test"]
	server.mu.RUnlock()
	if jokes != 2 || !importedOK || imported.Text != "Шутка про дождь и зонтик!" || !imported.IsAdult {
		t.Fatalf("imported joke state = count %d, joke %#v; want similar adult joke saved with its 18+ flag", jokes, imported)
	}
	if status == nil || status.Processed != 2 || !strings.Contains(status.Error, "Пропущено строк с полностью совпадающим текстом: 1") {
		t.Fatalf("CSV import status = %#v, want one exact duplicate skipped and both rows processed", status)
	}
}

func TestResolveClusterSlugAcceptsCSVSlugCurrentNameAndLegacyName(t *testing.T) {
	clusters := []Cluster{
		{Slug: "it", Name: "IT"},
		{Slug: "puns", Name: "Каламбуры"},
	}
	for raw, want := range map[string]string{
		"it":                "it",
		"IT":                "it",
		"IT и программисты": "it",
		"puns":              "puns",
		"Каламбуры":         "puns",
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
