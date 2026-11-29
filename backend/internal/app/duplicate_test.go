package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func newDuplicateFlowTestServer(t *testing.T) *Server {
	t.Helper()
	server, err := New(Config{JWTSecret: "duplicate-flow-test-secret"})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	t.Cleanup(server.Close)
	return server
}

func duplicateFlowRequest(server *Server, method, path, body string, user User) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.AddCookie(&http.Cookie{Name: "jg_session", Value: server.signToken(user)})
	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, request)
	return response
}

func TestCreateJokeBlocksExactTextButAllowsSimilarText(t *testing.T) {
	server := newDuplicateFlowTestServer(t)
	user := User{ID: 7, Username: "Автор", Role: "user"}
	server.users[user.ID] = user
	server.cacheJoke(Joke{ID: "1", Text: "Врач придумал новую шутку про дождь.", Cluster: server.clusters["puns"]})

	exact := duplicateFlowRequest(server, http.MethodPost, "/api/jokes", `{"text":"Врач придумал новую шутку про дождь.","cluster":"puns","triggers":["врач","дождь","шутка"]}`, user)
	if exact.Code != http.StatusConflict {
		t.Fatalf("exact duplicate status = %d, want %d; body: %s", exact.Code, http.StatusConflict, exact.Body.String())
	}

	similar := duplicateFlowRequest(server, http.MethodPost, "/api/jokes", `{"text":"Врач придумал новую шутку про дождь!","cluster":"puns","triggers":["врач","дождь","шутка"]}`, user)
	if similar.Code != http.StatusCreated {
		t.Fatalf("similar joke status = %d, want %d; body: %s", similar.Code, http.StatusCreated, similar.Body.String())
	}
}

func TestEditingJokeBlocksOnlyExactTextOwnedByAnotherJoke(t *testing.T) {
	server := newDuplicateFlowTestServer(t)
	user := User{ID: 7, Username: "Автор", Role: "user"}
	server.users[user.ID] = user
	server.cacheJoke(Joke{ID: "1", Text: "Первоначальный вариант шутки.", UserID: user.ID, Cluster: server.clusters["puns"]})
	server.cacheJoke(Joke{ID: "2", Text: "Текст уже существующей шутки.", UserID: 8, Cluster: server.clusters["puns"]})

	exact := duplicateFlowRequest(server, http.MethodPatch, "/api/jokes/1", `{"text":"Текст уже существующей шутки."}`, user)
	if exact.Code != http.StatusConflict {
		t.Fatalf("exact duplicate edit status = %d, want %d; body: %s", exact.Code, http.StatusConflict, exact.Body.String())
	}

	similar := duplicateFlowRequest(server, http.MethodPatch, "/api/jokes/1", `{"text":"Текст уже существующей шутки!"}`, user)
	if similar.Code != http.StatusOK {
		t.Fatalf("similar joke edit status = %d, want %d; body: %s", similar.Code, http.StatusOK, similar.Body.String())
	}
}

func TestAdminEditBlocksOnlyExactTextMatch(t *testing.T) {
	server := newDuplicateFlowTestServer(t)
	admin := User{ID: 7, Username: "Редактор", Role: "admin"}
	server.users[admin.ID] = admin
	server.cacheJoke(Joke{ID: "1", Text: "Текущий текст публикации.", UserID: 8, Cluster: server.clusters["puns"]})
	server.cacheJoke(Joke{ID: "2", Text: "Точный текст другой публикации.", UserID: 9, Cluster: server.clusters["puns"]})

	exact := duplicateFlowRequest(server, http.MethodPatch, "/api/admin/jokes/1", `{"text":"Точный текст другой публикации."}`, admin)
	if exact.Code != http.StatusConflict {
		t.Fatalf("exact duplicate admin edit status = %d, want %d; body: %s", exact.Code, http.StatusConflict, exact.Body.String())
	}

	similar := duplicateFlowRequest(server, http.MethodPatch, "/api/admin/jokes/1", `{"text":"Точный текст другой публикации!"}`, admin)
	if similar.Code != http.StatusOK {
		t.Fatalf("similar admin edit status = %d, want %d; body: %s", similar.Code, http.StatusOK, similar.Body.String())
	}
}

func TestAdminJokeWordSearchRequiresAllWords(t *testing.T) {
	server := newDuplicateFlowTestServer(t)
	admin := User{ID: 7, Username: "Редактор", Role: "admin"}
	server.users[admin.ID] = admin
	server.cacheJoke(Joke{ID: "1", Text: "Врач спросил про голову.", Cluster: server.clusters["puns"]})
	server.cacheJoke(Joke{ID: "2", Text: "Врач смотрел на голову.", Cluster: server.clusters["puns"]})
	server.cacheJoke(Joke{ID: "3", Text: "Врач спросил про спину.", Cluster: server.clusters["puns"]})

	path := "/api/admin/jokes?q=" + url.QueryEscape("врач голову") + "&page=1&limit=30"
	response := duplicateFlowRequest(server, http.MethodGet, path, "", admin)
	if response.Code != http.StatusOK {
		t.Fatalf("admin search status = %d, want %d; body: %s", response.Code, http.StatusOK, response.Body.String())
	}
	var payload struct {
		Jokes []Joke `json:"jokes"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(payload.Jokes) != 2 || payload.Jokes[0].ID == "3" || payload.Jokes[1].ID == "3" {
		t.Fatalf("word search results = %#v, want both jokes containing both words", payload.Jokes)
	}
}
