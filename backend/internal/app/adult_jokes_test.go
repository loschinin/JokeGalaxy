package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func newAdultTestServer(t *testing.T) *Server {
	t.Helper()
	server, err := New(Config{JWTSecret: "test-secret"})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	t.Cleanup(server.Close)
	return server
}

func adultTestRequest(server *Server, method, path, body string, userID int64) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	if userID > 0 {
		token := server.signToken(User{ID: userID, Role: "user"})
		request.AddCookie(&http.Cookie{Name: "jg_session", Value: token})
	}
	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, request)
	return response
}

func testBirthdayForAge(age int, today time.Time) time.Time {
	today = dateOnly(today.UTC())
	birthday := time.Date(today.Year()-age, today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)
	if birthday.After(today) {
		birthday = birthday.AddDate(0, 0, -1)
	}
	return birthday
}

func testUserAtAge(id int64, username, role string, age int) User {
	birthday := testBirthdayForAge(age, time.Now().UTC())
	return User{ID: id, Username: username, Role: role, BirthDate: &birthday}
}

func TestAgeFromYandexBirthday(t *testing.T) {
	today := time.Date(2026, time.November, 27, 0, 0, 0, 0, time.UTC)
	for _, test := range []struct {
		birthday string
		wantAge  int
		wantOK   bool
	}{
		{birthday: "2008-11-28", wantAge: 17, wantOK: true},
		{birthday: "2008-11-27", wantAge: 18, wantOK: true},
		{birthday: "2027-01-01", wantOK: false},
		{birthday: "not-a-date", wantOK: false},
		{birthday: "", wantOK: false},
	} {
		gotBirthday, gotOK := birthDateFromYandexBirthday(test.birthday, today)
		gotAge := 0
		if gotOK {
			gotAge, gotOK = ageFromBirthDate(&gotBirthday, today)
		}
		if gotAge != test.wantAge || gotOK != test.wantOK {
			t.Errorf("birthDateFromYandexBirthday(%q) = (%s, age %d, valid %t), want age %d, valid %t", test.birthday, gotBirthday.Format("2006-01-02"), gotAge, gotOK, test.wantAge, test.wantOK)
		}
	}
}

func TestUserAgeIsComputedDynamicallyFromBirthDate(t *testing.T) {
	birthday := time.Date(2008, time.November, 28, 0, 0, 0, 0, time.UTC)
	user := User{BirthDate: &birthday}
	beforeBirthday := time.Date(2026, time.November, 27, 12, 0, 0, 0, time.UTC)
	age, ok := user.ageAt(beforeBirthday)
	if !ok || age != 17 || user.isAdultAt(beforeBirthday) {
		t.Fatalf("age before birthday = (%d, %t), adult=%t; want 17, valid, not adult", age, ok, user.isAdultAt(beforeBirthday))
	}
	onBirthday := time.Date(2026, time.November, 28, 0, 0, 0, 0, time.UTC)
	age, ok = user.ageAt(onBirthday)
	if !ok || age != 18 || !user.isAdultAt(onBirthday) {
		t.Fatalf("age on birthday = (%d, %t), adult=%t; want 18, valid, adult", age, ok, user.isAdultAt(onBirthday))
	}
}

func TestAnonymousCanViewAdultJokesWhileKnownMinorsCannotAcrossPublicListSearchAndDetails(t *testing.T) {
	server := newAdultTestServer(t)
	server.users[1] = testUserAtAge(1, "Несовершеннолетний", "user", 17)
	server.users[2] = testUserAtAge(2, "Совершеннолетний", "user", 18)
	today := dateOnly(time.Now().UTC())
	server.users[4] = User{ID: 4, Username: "Младше года", Role: "user", BirthDate: &today}
	cluster := server.clusters["puns"]
	server.cacheJoke(Joke{ID: "1", Text: "secret adult phrase", Triggers: []string{"secretadult"}, Cluster: cluster, Author: Author{ID: "9", Username: "Автор"}, UserID: 9, IsAdult: true, CreatedAt: time.Now()})
	server.cacheJoke(Joke{ID: "2", Text: "safe public phrase", Triggers: []string{"safephrase"}, Cluster: cluster, Author: Author{ID: "9", Username: "Автор"}, UserID: 9, CreatedAt: time.Now()})

	for _, test := range []struct {
		name       string
		userID     int64
		allowAdult bool
	}{
		{name: "anonymous", allowAdult: true},
		{name: "minor", userID: 1},
		{name: "known age zero", userID: 4},
	} {
		t.Run(test.name, func(t *testing.T) {
			list := adultTestRequest(server, http.MethodGet, "/api/jokes?page=1&limit=50", "", test.userID)
			if list.Code != http.StatusOK {
				t.Fatalf("list status = %d, want 200", list.Code)
			}
			if got := list.Header().Get("Cache-Control"); got != "private, no-store" {
				t.Fatalf("list Cache-Control = %q, want private, no-store", got)
			}
			var payload struct {
				Jokes []Joke `json:"jokes"`
			}
			if err := json.Unmarshal(list.Body.Bytes(), &payload); err != nil {
				t.Fatalf("decode list: %v", err)
			}
			if test.allowAdult {
				if len(payload.Jokes) != 2 {
					t.Fatalf("anonymous list has %d jokes, want adult and safe jokes", len(payload.Jokes))
				}
			} else if len(payload.Jokes) != 1 || payload.Jokes[0].ID != "2" {
				t.Fatalf("public list exposed adult joke to a known minor: %#v", payload.Jokes)
			}

			search := adultTestRequest(server, http.MethodGet, "/api/search?q=secretadult&mode=text", "", test.userID)
			if search.Code != http.StatusOK {
				t.Fatalf("search status = %d, want 200", search.Code)
			}
			var result SearchResponse
			if err := json.Unmarshal(search.Body.Bytes(), &result); err != nil {
				t.Fatalf("decode search: %v", err)
			}
			adultJokeInSearch := false
			for _, joke := range result.Results {
				if joke.ID == "1" {
					adultJokeInSearch = true
					break
				}
			}
			if test.allowAdult && !adultJokeInSearch {
				t.Fatalf("anonymous search did not include the adult joke: %#v", result.Results)
			}
			if !test.allowAdult && adultJokeInSearch {
				t.Fatalf("search exposed an adult joke to a known minor: %#v", result.Results)
			}

			detail := adultTestRequest(server, http.MethodGet, "/api/jokes/1", "", test.userID)
			wantDetailStatus := http.StatusNotFound
			if test.allowAdult {
				wantDetailStatus = http.StatusOK
			}
			if detail.Code != wantDetailStatus {
				t.Fatalf("adult joke detail status = %d, want %d", detail.Code, wantDetailStatus)
			}
			edit := adultTestRequest(server, http.MethodPatch, "/api/jokes/1", `{"is_adult":false}`, test.userID)
			wantEditStatus := http.StatusNotFound
			if test.userID == 0 {
				wantEditStatus = http.StatusUnauthorized
			}
			if edit.Code != wantEditStatus {
				t.Fatalf("edit of adult joke status = %d, want %d", edit.Code, wantEditStatus)
			}
			ssr := adultTestRequest(server, http.MethodGet, "/joke/1", "", test.userID)
			wantSSRStatus := http.StatusNotFound
			if test.allowAdult {
				wantSSRStatus = http.StatusOK
				if !strings.Contains(ssr.Body.String(), "18+ · Для взрослых") {
					t.Fatal("anonymous SSR detail did not show the 18+ warning")
				}
			}
			if ssr.Code != wantSSRStatus {
				t.Fatalf("adult SSR detail status = %d, want %d", ssr.Code, wantSSRStatus)
			}
		})
	}

	adultList := adultTestRequest(server, http.MethodGet, "/api/map/jokes?page=1&limit=50", "", 2)
	var adultPayload struct {
		Jokes []Joke `json:"jokes"`
	}
	if err := json.Unmarshal(adultList.Body.Bytes(), &adultPayload); err != nil {
		t.Fatalf("decode adult list: %v", err)
	}
	if len(adultPayload.Jokes) != 2 {
		t.Fatalf("adult list has %d jokes, want 2", len(adultPayload.Jokes))
	}
	adultDetail := adultTestRequest(server, http.MethodGet, "/api/jokes/1", "", 2)
	if adultDetail.Code != http.StatusOK {
		t.Fatalf("adult detail status = %d, want 200", adultDetail.Code)
	}
	adultSearch := adultTestRequest(server, http.MethodGet, "/api/search?q=secretadult&mode=text", "", 2)
	if !strings.Contains(adultSearch.Body.String(), "secret adult phrase") {
		t.Fatal("adult search did not include adult content for a verified adult")
	}
	adultSuggestion := adultTestRequest(server, http.MethodPost, "/api/standup/suggest-jokes", `{"story":"Secret adult story has several words."}`, 2)
	if adultSuggestion.Code != http.StatusOK || !strings.Contains(adultSuggestion.Body.String(), "secret adult phrase") {
		t.Fatalf("adult standup suggestions status = %d or adult joke missing: %s", adultSuggestion.Code, adultSuggestion.Body.String())
	}
	minorSuggestion := adultTestRequest(server, http.MethodPost, "/api/standup/suggest-jokes", `{"story":"Secret adult story has several words."}`, 1)
	if minorSuggestion.Code != http.StatusOK || strings.Contains(minorSuggestion.Body.String(), "secret adult phrase") {
		t.Fatalf("underage standup suggestions exposed adult content: status=%d body=%s", minorSuggestion.Code, minorSuggestion.Body.String())
	}
}

func TestUnknownAgeUserCanViewAdultJokes(t *testing.T) {
	server := newAdultTestServer(t)
	server.users[3] = User{ID: 3, Username: "Возраст не указан", Role: "user"}
	server.users[9] = User{ID: 9, Username: "Автор", Role: "user"}
	cluster := server.clusters["puns"]
	server.cacheJoke(Joke{ID: "1", Text: "adult joke visible with warning", Triggers: []string{"unknownageadult"}, Cluster: cluster, Author: Author{ID: "9", Username: "Автор"}, UserID: 9, IsAdult: true, CreatedAt: time.Now()})

	list := adultTestRequest(server, http.MethodGet, "/api/jokes?page=1&limit=50", "", 3)
	var payload struct {
		Jokes []Joke `json:"jokes"`
	}
	if err := json.Unmarshal(list.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode unknown-age list: %v", err)
	}
	if len(payload.Jokes) != 1 || !payload.Jokes[0].IsAdult {
		t.Fatalf("unknown-age user did not receive adult joke: %#v", payload.Jokes)
	}
	me := adultTestRequest(server, http.MethodGet, "/api/me", "", 3)
	var mePayload struct {
		User struct {
			Age      int  `json:"age"`
			AgeKnown bool `json:"age_known"`
		} `json:"user"`
	}
	if err := json.Unmarshal(me.Body.Bytes(), &mePayload); err != nil {
		t.Fatalf("decode current user with unknown age: %v", err)
	}
	if mePayload.User.Age != 0 || mePayload.User.AgeKnown {
		t.Fatalf("unknown age API value = age %d, known %t; want zero and unknown", mePayload.User.Age, mePayload.User.AgeKnown)
	}
	mapResponse := adultTestRequest(server, http.MethodGet, "/api/map/jokes?page=1&limit=50", "", 3)
	if mapResponse.Code != http.StatusOK || !strings.Contains(mapResponse.Body.String(), "adult joke visible with warning") {
		t.Fatalf("unknown-age map did not include adult joke: status=%d body=%s", mapResponse.Code, mapResponse.Body.String())
	}

	detail := adultTestRequest(server, http.MethodGet, "/api/jokes/1", "", 3)
	if detail.Code != http.StatusOK {
		t.Fatalf("unknown-age detail status = %d, want 200", detail.Code)
	}
	search := adultTestRequest(server, http.MethodGet, "/api/search?q=unknownageadult&mode=text", "", 3)
	if search.Code != http.StatusOK || !strings.Contains(search.Body.String(), "adult joke visible with warning") {
		t.Fatalf("unknown-age search did not include adult joke: status=%d body=%s", search.Code, search.Body.String())
	}
	suggestions := adultTestRequest(server, http.MethodPost, "/api/standup/suggest-jokes", `{"story":"An adult joke visible with warning."}`, 3)
	if suggestions.Code != http.StatusOK || !strings.Contains(suggestions.Body.String(), "adult joke visible with warning") {
		t.Fatalf("unknown-age standup suggestions did not include adult joke: status=%d body=%s", suggestions.Code, suggestions.Body.String())
	}
	ssr := adultTestRequest(server, http.MethodGet, "/joke/1", "", 3)
	if ssr.Code != http.StatusOK || !strings.Contains(ssr.Body.String(), "18+ · Для взрослых") {
		t.Fatalf("unknown-age SSR detail is missing the 18+ warning: status=%d body=%s", ssr.Code, ssr.Body.String())
	}
	for _, path := range []string{"/cluster/puns", "/tag/unknownageadult", "/user/9"} {
		response := adultTestRequest(server, http.MethodGet, path, "", 3)
		if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "adult joke visible with warning") || !strings.Contains(response.Body.String(), "18+ · Для взрослых") {
			t.Errorf("unknown-age SSR collection %s did not show the adult joke with its warning: status=%d body=%s", path, response.Code, response.Body.String())
		}
	}
}

func TestAnonymousCanViewAdultContentWhileMinorsAreFilteredFromMapCollectionsAndSEO(t *testing.T) {
	server := newAdultTestServer(t)
	server.users[1] = testUserAtAge(1, "Несовершеннолетний", "user", 17)
	server.users[2] = testUserAtAge(2, "Совершеннолетний", "user", 18)
	server.users[9] = User{ID: 9, Username: "Автор", Role: "user"}
	cluster := server.clusters["puns"]
	server.cacheJoke(Joke{ID: "1", Text: "private adult collection phrase", Triggers: []string{"adultonlytag"}, Cluster: cluster, Author: Author{ID: "9", Username: "Автор"}, UserID: 9, IsAdult: true, CreatedAt: time.Now()})
	server.cacheJoke(Joke{ID: "2", Text: "safe collection phrase", Triggers: []string{"safecollection"}, Cluster: cluster, Author: Author{ID: "9", Username: "Автор"}, UserID: 9, CreatedAt: time.Now()})

	for _, test := range []struct {
		name       string
		userID     int64
		allowAdult bool
	}{
		{name: "anonymous", allowAdult: true},
		{name: "minor", userID: 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			mapResponse := adultTestRequest(server, http.MethodGet, "/api/map/jokes?page=1&limit=50", "", test.userID)
			var mapPayload struct {
				Jokes []Joke `json:"jokes"`
			}
			if err := json.Unmarshal(mapResponse.Body.Bytes(), &mapPayload); err != nil {
				t.Fatalf("decode map response: %v", err)
			}
			if test.allowAdult {
				if len(mapPayload.Jokes) != 2 {
					t.Fatalf("anonymous map has %d jokes, want adult and safe jokes", len(mapPayload.Jokes))
				}
			} else if len(mapPayload.Jokes) != 1 || mapPayload.Jokes[0].ID != "2" {
				t.Fatalf("map exposed adult content to a known minor: %#v", mapPayload.Jokes)
			}

			triggers := adultTestRequest(server, http.MethodGet, "/api/triggers", "", test.userID)
			if gotAdultTag := strings.Contains(triggers.Body.String(), "adultonlytag"); gotAdultTag != test.allowAdult {
				t.Fatalf("adult-only tag visibility = %t, want %t: %s", gotAdultTag, test.allowAdult, triggers.Body.String())
			}
			for _, path := range []string{"/cluster/puns", "/tag/adultonlytag", "/user/9"} {
				response := adultTestRequest(server, http.MethodGet, path, "", test.userID)
				if response.Code != http.StatusOK {
					t.Fatalf("GET %s status = %d, want 200", path, response.Code)
				}
				if got := response.Header().Get("Cache-Control"); got != "private, no-store" {
					t.Errorf("GET %s Cache-Control = %q, want private, no-store", path, got)
				}
				gotAdultJoke := strings.Contains(response.Body.String(), "private adult collection phrase")
				gotWarning := strings.Contains(response.Body.String(), "18+ · Для взрослых")
				if test.allowAdult {
					if !gotAdultJoke || !gotWarning {
						t.Errorf("GET %s did not show the adult joke with its 18+ warning", path)
					}
				} else if gotAdultJoke || gotWarning {
					t.Errorf("GET %s exposed adult content or its warning in SSR HTML", path)
				}
			}
		})
	}

	adultMap := adultTestRequest(server, http.MethodGet, "/api/map/jokes?page=1&limit=50", "", 2)
	if !strings.Contains(adultMap.Body.String(), "private adult collection phrase") {
		t.Fatal("adult map response did not include adult content for a verified adult")
	}
	for _, path := range []string{"/cluster/puns", "/tag/adultonlytag", "/user/9"} {
		response := adultTestRequest(server, http.MethodGet, path, "", 2)
		if !strings.Contains(response.Body.String(), "private adult collection phrase") {
			t.Errorf("adult GET %s did not include adult content", path)
		}
	}

	sitemap := adultTestRequest(server, http.MethodGet, "/sitemap.xml", "", 2)
	if strings.Contains(sitemap.Body.String(), "/joke/1") || strings.Contains(sitemap.Body.String(), "/tag/adultonlytag") {
		t.Fatalf("sitemap included adult-only joke or tag: %s", sitemap.Body.String())
	}
}

func TestYandexUserBirthdayIsStoredAndRetainedWhenUnavailable(t *testing.T) {
	server := newAdultTestServer(t)
	birthday := testBirthdayForAge(17, time.Now().UTC())
	user, err := server.upsertYandexUser(context.Background(), "yandex-1", "test@example.com", "Tester", "", &birthday)
	if err != nil {
		t.Fatalf("upsertYandexUser() error = %v", err)
	}
	if user.BirthDate == nil || !user.BirthDate.Equal(birthday) {
		t.Fatalf("stored birth date = %v, want %s", user.BirthDate, birthday.Format("2006-01-02"))
	}
	wantAge, ok := ageFromBirthDate(&birthday, time.Now().UTC())
	if !ok || user.Age != wantAge || !user.AgeKnown {
		t.Fatalf("computed age = %d, valid=%t, known=%t; want %d and known", user.Age, ok, user.AgeKnown, wantAge)
	}

	updated, err := server.upsertYandexUser(context.Background(), "yandex-1", "test@example.com", "Tester", "", nil)
	if err != nil {
		t.Fatalf("upsertYandexUser() without birthday error = %v", err)
	}
	if updated.BirthDate == nil || !updated.BirthDate.Equal(birthday) {
		t.Fatalf("birth date after provider omitted it = %v, want retained date %s", updated.BirthDate, birthday.Format("2006-01-02"))
	}
	response := adultTestRequest(server, http.MethodGet, "/api/me", "", updated.ID)
	var payload struct {
		User User `json:"user"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode current user: %v", err)
	}
	if payload.User.Age != wantAge {
		t.Fatalf("/api/me computed age = %d, want %d", payload.User.Age, wantAge)
	}

	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(response.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("decode current user envelope: %v", err)
	}
	var userJSON map[string]json.RawMessage
	if err := json.Unmarshal(envelope["user"], &userJSON); err != nil {
		t.Fatalf("decode serialized user: %v", err)
	}
	if _, exposed := userJSON["birth_date"]; exposed {
		t.Fatal("/api/me must not expose the private birth date")
	}
}

func TestCreateAndEditJokesSupportAdultFlagWithOwnerAuthorization(t *testing.T) {
	server := newAdultTestServer(t)
	server.users[1] = testUserAtAge(1, "Автор", "user", 18)
	server.users[2] = testUserAtAge(2, "Другой", "user", 18)
	server.users[3] = testUserAtAge(3, "Редактор", "admin", 18)

	created := adultTestRequest(server, http.MethodPost, "/api/jokes", `{"text":"An original joke here","cluster":"puns","triggers":["original"],"is_adult":true}`, 1)
	if created.Code != http.StatusCreated {
		t.Fatalf("create status = %d, want 201: %s", created.Code, created.Body.String())
	}
	var createdJoke Joke
	if err := json.Unmarshal(created.Body.Bytes(), &createdJoke); err != nil {
		t.Fatalf("decode created joke: %v", err)
	}
	if !createdJoke.IsAdult {
		t.Fatal("created joke lost its 18+ flag")
	}

	server.cacheJoke(Joke{ID: "100", Text: "A joke that belongs to the author", Triggers: []string{"owner"}, Cluster: server.clusters["puns"], Author: Author{ID: "1", Username: "Автор"}, UserID: 1})
	unauthorized := adultTestRequest(server, http.MethodPatch, "/api/jokes/100", `{"is_adult":true}`, 2)
	if unauthorized.Code != http.StatusForbidden {
		t.Fatalf("non-owner edit status = %d, want 403", unauthorized.Code)
	}
	if joke, _ := server.getJoke(context.Background(), 100); joke.IsAdult {
		t.Fatal("non-owner changed the 18+ flag")
	}

	updated := adultTestRequest(server, http.MethodPatch, "/api/jokes/100", `{"text":"Updated own joke text","cluster":"puns","triggers":["edited"],"is_adult":true}`, 1)
	if updated.Code != http.StatusOK {
		t.Fatalf("owner edit status = %d, want 200: %s", updated.Code, updated.Body.String())
	}
	if joke, _ := server.getJoke(context.Background(), 100); !joke.IsAdult || joke.Text != "Updated own joke text" || len(joke.Triggers) != 1 || joke.Triggers[0] != "edited" {
		t.Fatalf("owner edit was not persisted correctly: %#v", joke)
	}

	admin := adultTestRequest(server, http.MethodPatch, "/api/admin/jokes/100", `{"is_adult":false}`, 3)
	if admin.Code != http.StatusOK {
		t.Fatalf("admin update status = %d, want 200: %s", admin.Code, admin.Body.String())
	}
	if joke, _ := server.getJoke(context.Background(), 100); joke.IsAdult {
		t.Fatal("admin could not clear the 18+ flag")
	}
}
