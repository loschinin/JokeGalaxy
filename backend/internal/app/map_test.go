package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
)

type jokeListResponse struct {
	Jokes   []Joke `json:"jokes"`
	HasMore bool   `json:"has_more"`
}

func requestJokePage(t *testing.T, server *Server, path string) jokeListResponse {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, path, nil)
	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("GET %s status = %d, want %d", path, response.Code, http.StatusOK)
	}
	var payload jokeListResponse
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode GET %s response: %v", path, err)
	}
	return payload
}

func TestPublicAndMapJokeListsIncludeAllJokes(t *testing.T) {
	server, err := New(Config{})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	defer server.Close()

	server.cacheJoke(Joke{ID: "1", Text: "Обычная шутка"})
	server.cacheJoke(Joke{ID: "2", Text: "Ещё одна шутка в коллекции"})

	publicPage := requestJokePage(t, server, "/api/jokes?page=1&limit=50")
	if len(publicPage.Jokes) != 2 {
		t.Fatalf("public joke list = %#v, want both jokes", publicPage.Jokes)
	}
	foundSecondJoke := false
	for _, joke := range publicPage.Jokes {
		if joke.ID == "2" { foundSecondJoke = true }
	}
	if !foundSecondJoke {
		t.Fatal("public feed omitted a joke")
	}

	firstMapPage := requestJokePage(t, server, "/api/map/jokes?page=1&limit=1")
	if len(firstMapPage.Jokes) != 1 || !firstMapPage.HasMore {
		t.Fatalf("first map page = %#v, want one joke and has_more=true", firstMapPage)
	}
	secondMapPage := requestJokePage(t, server, "/api/map/jokes?page=2&limit=1")
	if len(secondMapPage.Jokes) != 1 || secondMapPage.HasMore {
		t.Fatalf("second map page = %#v, want one joke and has_more=false", secondMapPage)
	}

	foundSecondJoke = false
	for _, joke := range append(firstMapPage.Jokes, secondMapPage.Jokes...) {
		if joke.ID == "2" { foundSecondJoke = true }
	}
	if !foundSecondJoke {
		t.Fatal("paginated map results did not include the second joke")
	}
}

func TestMapJokeListUsesLargeDefaultAndFeedKeepsFiftyItemCap(t *testing.T) {
	server, err := New(Config{})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	defer server.Close()

	for id := 1; id <= 70; id++ {
		server.cacheJoke(Joke{ID: strconv.Itoa(id), Text: "Шутка"})
	}

	mapDefaultPage := requestJokePage(t, server, "/api/map/jokes?page=1")
	if len(mapDefaultPage.Jokes) != 70 || mapDefaultPage.HasMore {
		t.Fatalf("map default page has %d jokes, has_more=%t; want all 70 in one response", len(mapDefaultPage.Jokes), mapDefaultPage.HasMore)
	}
	mapLargePage := requestJokePage(t, server, "/api/map/jokes?page=1&limit=70")
	if len(mapLargePage.Jokes) != 70 || mapLargePage.HasMore {
		t.Fatalf("map limit=70 page has %d jokes, has_more=%t; want all 70", len(mapLargePage.Jokes), mapLargePage.HasMore)
	}

	publicPage := requestJokePage(t, server, "/api/jokes?page=1&limit=5000")
	if len(publicPage.Jokes) != maxPublicJokePageLimit || !publicPage.HasMore {
		t.Fatalf("public page has %d jokes, has_more=%t; want the strict 50-item cap", len(publicPage.Jokes), publicPage.HasMore)
	}
}

func TestMapPageLimitDefaultsAndMaximums(t *testing.T) {
	if got := normalizeJokePageLimit(0, defaultMapJokePageLimit, maxMapJokePageLimit); got != 5000 {
		t.Fatalf("omitted map limit = %d, want 5000", got)
	}
	if got := normalizeJokePageLimit(20000, defaultMapJokePageLimit, maxMapJokePageLimit); got != 10000 {
		t.Fatalf("map limit above maximum = %d, want 10000", got)
	}
	if got := normalizeJokePageLimit(5000, defaultJokePageLimit, maxPublicJokePageLimit); got != 50 {
		t.Fatalf("feed limit above maximum = %d, want 50", got)
	}
}
