package app

import (
	"encoding/csv"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
)

func newCSVExportTestServer(t *testing.T) *Server {
	t.Helper()
	server, err := New(Config{JWTSecret: "csv-export-test-secret"})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	t.Cleanup(server.Close)
	return server
}

func csvExportRequest(server *Server, user User) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodGet, "/api/admin/export-csv", nil)
	request.AddCookie(&http.Cookie{Name: "jg_session", Value: server.signToken(user)})
	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, request)
	return response
}

func parseExportedJokeCSV(t *testing.T, response *httptest.ResponseRecorder) [][]string {
	t.Helper()
	body := response.Body.String()
	if !strings.HasPrefix(body, "\ufeff") {
		t.Fatal("CSV export is missing the UTF-8 BOM")
	}
	reader := csv.NewReader(strings.NewReader(strings.TrimPrefix(body, "\ufeff")))
	reader.Comma = ';'
	records, err := reader.ReadAll()
	if err != nil {
		t.Fatalf("read exported CSV: %v", err)
	}
	return records
}

func TestAdminCSVExportIncludesFullCurrentCollectionAndCanBeImported(t *testing.T) {
	server := newCSVExportTestServer(t)
	admin := User{ID: 7, Username: "Редактор", Role: "admin"}
	server.users[admin.ID] = admin

	base := time.Date(2026, time.November, 27, 12, 0, 0, 0, time.UTC)
	for id := 1; id <= 35; id++ {
		text := fmt.Sprintf("Шутка номер %02d", id)
		switch id {
		case 34:
			text = "Текст; с \"кавычками\" и\nпереводом строки"
		case 35:
			text = "=1+1; \"формула\""
		}
		server.cacheJoke(Joke{
			ID:        strconv.Itoa(id),
			Text:      text,
			Triggers:  []string{"шутка", "экспорт"},
			Cluster:   server.clusters["puns"],
			CreatedAt: base.Add(time.Duration(id) * time.Minute),
			IsAdult:   id == 12,
		})
	}

	response := csvExportRequest(server, admin)
	if response.Code != http.StatusOK {
		t.Fatalf("export status = %d, want %d; body: %s", response.Code, http.StatusOK, response.Body.String())
	}
	if got := response.Header().Get("Content-Type"); got != "text/csv; charset=utf-8" {
		t.Errorf("Content-Type = %q, want UTF-8 CSV", got)
	}
	if got := response.Header().Get("Cache-Control"); got != "private, no-store" {
		t.Errorf("Cache-Control = %q, want private, no-store", got)
	}
	if got := response.Header().Get("Content-Disposition"); !strings.HasPrefix(got, "attachment; filename=\"jokegalaxy-jokes-") || !strings.HasSuffix(got, ".csv\"") {
		t.Errorf("Content-Disposition = %q, want a dated CSV attachment", got)
	}

	records := parseExportedJokeCSV(t, response)
	if len(records) != 36 {
		t.Fatalf("exported CSV record count = %d, want header plus all 35 jokes", len(records))
	}
	if !reflect.DeepEqual(records[0], jokeCSVExportColumns) {
		t.Fatalf("CSV columns = %#v, want %#v", records[0], jokeCSVExportColumns)
	}

	ids := make(map[string]bool, len(records)-1)
	for _, row := range records[1:] {
		if len(row) != len(jokeCSVExportColumns) {
			t.Fatalf("CSV row has %d fields, want %d: %#v", len(row), len(jokeCSVExportColumns), row)
		}
		ids[row[0]] = true
	}
	for id := 1; id <= 35; id++ {
		if !ids[strconv.Itoa(id)] {
			t.Errorf("CSV is missing stored joke %d", id)
		}
	}
	if got := records[1][1]; got != "'=1+1; \"формула\"" {
		t.Errorf("formula-like text = %q, want spreadsheet-safe prefix", got)
	}
	if got := records[1][3]; got != "Каламбуры и игра слов" {
		t.Errorf("exported cluster = %q, want the Russian display name", got)
	}
	if got := records[2][1]; got != "Текст; с \"кавычками\" и\nпереводом строки" {
		t.Errorf("quoted multiline text = %q, want original text", got)
	}
	if got := records[24][4]; got != "true" {
		t.Errorf("adult joke is_adult column = %q, want true", got)
	}

	imported, err := parseCSVJokes(records)
	if err != nil {
		t.Fatalf("exported CSV cannot be parsed by importer: %v", err)
	}
	if len(imported) != 35 {
		t.Errorf("importer parsed %d exported jokes, want 35", len(imported))
	}
	if len(imported) > 0 {
		if imported[0].cluster != "Каламбуры и игра слов" {
			t.Errorf("imported cluster value = %q, want the Russian display name", imported[0].cluster)
		}
		if slug := resolveClusterSlug(imported[0].cluster, server.clusterList()); slug != "puns" {
			t.Errorf("imported cluster name resolved to %q, want puns", slug)
		}
	}
	adultFlagPreserved := false
	for _, item := range imported {
		if item.sourceID == "12" {
			adultFlagPreserved = item.isAdult
			break
		}
	}
	if !adultFlagPreserved {
		t.Error("reimporting the export did not preserve joke 12's is_adult flag")
	}

	// Each download reads the current store, so newly saved jokes are included
	// without relying on the admin browser's paginated list.
	server.cacheJoke(Joke{
		ID:        "36",
		Text:      "Новая публикация после предыдущего экспорта",
		Triggers:  []string{"новая"},
		Cluster:   server.clusters["puns"],
		CreatedAt: base.Add(36 * time.Minute),
	})
	updated := parseExportedJokeCSV(t, csvExportRequest(server, admin))
	if len(updated) != 37 || updated[1][0] != "36" {
		t.Fatalf("second export has %d records and newest ID %q, want 36 jokes with ID 36 first", len(updated)-1, updated[1][0])
	}
}

func TestAdminCSVExportRequiresAdminRole(t *testing.T) {
	server := newCSVExportTestServer(t)
	regularUser := User{ID: 9, Username: "Пользователь", Role: "user"}
	server.users[regularUser.ID] = regularUser

	for _, test := range []struct {
		name string
		user User
		want int
	}{
		{name: "unauthenticated", want: http.StatusUnauthorized},
		{name: "non-admin", user: regularUser, want: http.StatusForbidden},
	} {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/api/admin/export-csv", nil)
			if test.user.ID != 0 {
				request.AddCookie(&http.Cookie{Name: "jg_session", Value: server.signToken(test.user)})
			}
			response := httptest.NewRecorder()
			server.Handler().ServeHTTP(response, request)
			if response.Code != test.want {
				t.Fatalf("status = %d, want %d; body: %s", response.Code, test.want, response.Body.String())
			}
			if got := response.Header().Get("Cache-Control"); got != "private, no-store" {
				t.Errorf("Cache-Control = %q, want private, no-store", got)
			}
		})
	}
}
