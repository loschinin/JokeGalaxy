package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func standupAPIRequest(server *Server, method, path, body string, userID int64) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	if userID > 0 {
		user := server.users[userID]
		request.AddCookie(&http.Cookie{Name: "jg_session", Value: server.signToken(user)})
	}
	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, request)
	return response
}

func newStandupTestServer(t *testing.T) *Server {
	t.Helper()
	server, err := New(Config{})
	if err != nil {
		t.Fatalf("create server: %v", err)
	}
	server.users[1] = User{ID: 1, Username: "Автор один", Role: "user", StandupCredits: 50}
	server.users[2] = User{ID: 2, Username: "Автор два", Role: "user", StandupCredits: 50}
	t.Cleanup(server.Close)
	return server
}

func TestStandupDraftAndHistoryAreScopedToSignedInUser(t *testing.T) {
	server := newStandupTestServer(t)
	first := standupAPIRequest(server, http.MethodPut, "/api/standup/draft", `{"story":"Моя личная история, которую нужно сохранить.","style":"custom","joke_ids":["3","3","invalid"]}`, 1)
	if first.Code != http.StatusOK {
		t.Fatalf("save draft status = %d, body=%s", first.Code, first.Body.String())
	}
	var firstPayload struct {
		Script StandupScript `json:"script"`
	}
	if err := json.Unmarshal(first.Body.Bytes(), &firstPayload); err != nil {
		t.Fatalf("decode saved draft: %v", err)
	}
	if firstPayload.Script.ID == "" || !firstPayload.Script.IsDraft || firstPayload.Script.Story == "" {
		t.Fatalf("saved draft = %#v, want a persisted private draft", firstPayload.Script)
	}
	if len(firstPayload.Script.JokeIDs) != 1 || firstPayload.Script.JokeIDs[0] != "3" {
		t.Fatalf("saved joke ids = %#v, want a de-duplicated valid id", firstPayload.Script.JokeIDs)
	}

	updated := standupAPIRequest(server, http.MethodPut, "/api/standup/draft", `{"story":"Обновлённая личная история для монолога.","style":"carlin","joke_ids":[]}`, 1)
	if updated.Code != http.StatusOK {
		t.Fatalf("update draft status = %d, body=%s", updated.Code, updated.Body.String())
	}
	var updatedPayload struct {
		Script StandupScript `json:"script"`
	}
	if err := json.Unmarshal(updated.Body.Bytes(), &updatedPayload); err != nil {
		t.Fatalf("decode updated draft: %v", err)
	}
	if updatedPayload.Script.ID != firstPayload.Script.ID || updatedPayload.Script.Story != "Обновлённая личная история для монолога." || updatedPayload.Script.Style != "carlin" {
		t.Fatalf("updated draft = %#v, want the same draft with new content", updatedPayload.Script)
	}

	ownerHistory := standupAPIRequest(server, http.MethodGet, "/api/standup/history?page=1&limit=20", "", 1)
	if ownerHistory.Code != http.StatusOK {
		t.Fatalf("owner history status = %d, body=%s", ownerHistory.Code, ownerHistory.Body.String())
	}
	var ownerPayload struct {
		Scripts []StandupScript `json:"scripts"`
	}
	if err := json.Unmarshal(ownerHistory.Body.Bytes(), &ownerPayload); err != nil {
		t.Fatalf("decode owner history: %v", err)
	}
	if len(ownerPayload.Scripts) != 1 || ownerPayload.Scripts[0].ID != firstPayload.Script.ID {
		t.Fatalf("owner history = %#v, want only the owner's draft", ownerPayload.Scripts)
	}

	otherHistory := standupAPIRequest(server, http.MethodGet, "/api/standup/history?user_id=1", "", 2)
	if otherHistory.Code != http.StatusOK {
		t.Fatalf("other user's history status = %d, body=%s", otherHistory.Code, otherHistory.Body.String())
	}
	var otherPayload struct {
		Scripts []StandupScript `json:"scripts"`
	}
	if err := json.Unmarshal(otherHistory.Body.Bytes(), &otherPayload); err != nil {
		t.Fatalf("decode other user's history: %v", err)
	}
	if len(otherPayload.Scripts) != 0 || strings.Contains(otherHistory.Body.String(), "личная история") {
		t.Fatalf("another user received private standup history: %s", otherHistory.Body.String())
	}

	unauthorized := standupAPIRequest(server, http.MethodGet, "/api/standup/history", "", 0)
	if unauthorized.Code != http.StatusUnauthorized {
		t.Fatalf("unauthorized history status = %d, want %d", unauthorized.Code, http.StatusUnauthorized)
	}
	publicProfile := standupAPIRequest(server, http.MethodGet, "/api/users/1", "", 2)
	if publicProfile.Code != http.StatusOK || strings.Contains(publicProfile.Body.String(), "история") || strings.Contains(publicProfile.Body.String(), "generated_text") {
		t.Fatalf("public profile exposed private standup data: status=%d body=%s", publicProfile.Code, publicProfile.Body.String())
	}
}

func TestOnlyOwnerCanEditGeneratedStandup(t *testing.T) {
	server := newStandupTestServer(t)
	draft, err := server.saveStandupDraft(context.Background(), 1, "Секретная история пользователя.", "custom", nil)
	if err != nil {
		t.Fatalf("save test draft: %v", err)
	}
	if err := server.completeStandupGeneration(context.Background(), 1, draft.ID, "Первый вариант монолога."); err != nil {
		t.Fatalf("complete test generation: %v", err)
	}

	forbidden := standupAPIRequest(server, http.MethodPatch, "/api/standup/history/"+draft.ID, `{"generated_text":"Чужая правка."}`, 2)
	if forbidden.Code != http.StatusNotFound {
		t.Fatalf("non-owner edit status = %d, want hidden 404; body=%s", forbidden.Code, forbidden.Body.String())
	}

	updated := standupAPIRequest(server, http.MethodPatch, "/api/standup/history/"+draft.ID, `{"generated_text":"Моя отредактированная версия."}`, 1)
	if updated.Code != http.StatusOK {
		t.Fatalf("owner edit status = %d, body=%s", updated.Code, updated.Body.String())
	}
	history := standupAPIRequest(server, http.MethodGet, "/api/standup/history", "", 1)
	var payload struct {
		Scripts []StandupScript `json:"scripts"`
	}
	if err := json.Unmarshal(history.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode edited history: %v", err)
	}
	if len(payload.Scripts) != 1 || payload.Scripts[0].GeneratedText != "Моя отредактированная версия." || payload.Scripts[0].IsDraft {
		t.Fatalf("edited standup = %#v", payload.Scripts)
	}

	uneditableDraft, err := server.saveStandupDraft(context.Background(), 1, "Это ещё только черновик.", "custom", nil)
	if err != nil {
		t.Fatalf("save second draft: %v", err)
	}
	editDraft := standupAPIRequest(server, http.MethodPatch, "/api/standup/history/"+uneditableDraft.ID, `{"generated_text":"Нельзя подменить черновик."}`, 1)
	if editDraft.Code != http.StatusNotFound {
		t.Fatalf("draft edit status = %d, want %d", editDraft.Code, http.StatusNotFound)
	}
}
