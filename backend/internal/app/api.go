package app

import (
	"context"
	"net/url"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
)

func (s *Server) handleClusters(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"clusters": s.clusterList()})
}

func (s *Server) handleListJokes(w http.ResponseWriter, r *http.Request) {
	s.handleJokesList(w, r, defaultJokePageLimit, maxPublicJokePageLimit)
}

func (s *Server) handleListMapJokes(w http.ResponseWriter, r *http.Request) {
	s.handleJokesList(w, r, defaultMapJokePageLimit, maxMapJokePageLimit)
}

func (s *Server) handleJokesList(w http.ResponseWriter, r *http.Request, defaultLimit, maxLimit int) {
	w.Header().Set("Cache-Control", "private, no-store")
	query := r.URL.Query()
	page, _ := strconv.Atoi(query.Get("page"))
	limit, err := strconv.Atoi(query.Get("limit"))
	if err != nil { limit = 0 }
	limit = normalizeJokePageLimit(limit, defaultLimit, maxLimit)
	cluster, trigger := query.Get("cluster"), query.Get("tag")
	author := query.Get("author")
	favoritesOnly := query.Get("favorites") == "true" || query.Get("only_favorites") == "true"
	viewer, authenticated := s.userFromRequest(r)
	userID, allowAdult := int64(0), true
	if authenticated { userID, allowAdult = viewer.ID, viewer.canViewAdultJokes() }
	items, hasMore := s.listJokesWithAdult(r.Context(), page, limit, cluster, trigger, author, query.Get("sort"), favoritesOnly, userID, maxLimit, allowAdult)
	s.populateJokeRelations(r.Context(), items, userID)
	writeJSON(w, http.StatusOK, map[string]any{"jokes": items, "has_more": hasMore, "page": maxInt(page, 1)})
}

func (s *Server) populateJokeRelations(ctx context.Context, items []Joke, userID int64) {
	if userID <= 0 || len(items) == 0 { return }
	if s.db != nil {
		placeholders := make([]string, len(items))
		args := make([]any, len(items)+1)
		args[0] = userID
		for index, joke := range items {
			placeholders[index] = fmt.Sprintf("$%d", index+2)
			args[index+1] = parseID(joke.ID)
		}
		query := fmt.Sprintf(`
SELECT j.id,
       EXISTS(SELECT 1 FROM joke_likes jl WHERE jl.user_id=$1 AND jl.joke_id=j.id),
       EXISTS(SELECT 1 FROM joke_favorites jf WHERE jf.user_id=$1 AND jf.joke_id=j.id)
FROM jokes j
WHERE j.id IN (%s)`, strings.Join(placeholders, ","))
		rows, err := s.db.QueryContext(ctx, query, args...)
		if err != nil { return }
		defer rows.Close()
		type relationState struct { liked, favorited bool }
		states := make(map[int64]relationState, len(items))
		for rows.Next() {
			var id int64
			var state relationState
			if rows.Scan(&id, &state.liked, &state.favorited) == nil { states[id] = state }
		}
		for index := range items {
			state := states[parseID(items[index].ID)]
			items[index].Liked, items[index].Favorited = state.liked, state.favorited
		}
		return
	}
	s.mu.RLock()
	for index := range items {
		id := parseID(items[index].ID)
		items[index].Liked = s.likes[Relation{UserID: userID, JokeID: id}]
		items[index].Favorited = s.favorites[Relation{UserID: userID, JokeID: id}]
	}
	s.mu.RUnlock()
}

func (s *Server) handleGetJoke(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	id := pathID(r)
	if id == 0 { writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Неверный номер шутки."}); return }
	joke, ok := s.getJoke(r.Context(), id)
	if !ok || !canViewJoke(joke, s.canViewAdultJokes(r)) { writeJSON(w, http.StatusNotFound, map[string]string{"error": "Шутка не найдена."}); return }
	if userID := s.currentUserID(r); userID > 0 {
		if s.db != nil { _ = s.db.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM joke_likes WHERE user_id=$1 AND joke_id=$2), EXISTS(SELECT 1 FROM joke_favorites WHERE user_id=$1 AND joke_id=$2)`, userID, id).Scan(&joke.Liked, &joke.Favorited) } else {
			s.mu.RLock(); joke.Liked = s.likes[Relation{UserID: userID, JokeID: id}]; joke.Favorited = s.favorites[Relation{UserID: userID, JokeID: id}]; s.mu.RUnlock()
		}
	}
	writeJSON(w, http.StatusOK, joke)
}

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	if len([]rune(query)) > 300 { writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Запрос слишком длинный."}); return }
	result := s.searchWithAdult(r.Context(), query, r.URL.Query().Get("mode"), s.canViewAdultJokes(r))
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handlePopularTriggers(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	counts := make(map[string]int)
	allowAdult := s.canViewAdultJokes(r)
	s.mu.RLock()
	for _, joke := range s.jokes {
		if joke.IsAdult && !allowAdult { continue }
		for _, trigger := range joke.Triggers { counts[trigger]++ }
	}
	s.mu.RUnlock()
	type triggerCount struct { Tag string `json:"tag"`; Count int `json:"count"` }
	items := make([]triggerCount, 0, len(counts))
	for tag, count := range counts { items = append(items, triggerCount{tag, count}) }
	sort.Slice(items, func(i, j int) bool { if items[i].Count == items[j].Count { return items[i].Tag < items[j].Tag }; return items[i].Count > items[j].Count })
	if len(items) > 20 { items = items[:20] }
	writeJSON(w, http.StatusOK, map[string]any{"triggers": items})
}

func (s *Server) handleAnalyzeJoke(w http.ResponseWriter, r *http.Request) {
	var input struct { Text string `json:"text"` }
	if !decodeJSON(w, r, &input) { return }
	input.Text = strings.TrimSpace(input.Text)
	if len([]rune(input.Text)) < 8 || len([]rune(input.Text)) > 1400 { writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Добавьте шутку длиной от 8 до 1400 символов."}); return }
	analysis := s.analyze(r.Context(), input.Text)
	writeJSON(w, http.StatusOK, analysis)
}

func (s *Server) analyze(ctx context.Context, text string) struct { Triggers []string `json:"triggers"`; Cluster string `json:"cluster"` } {
	if result, err := s.ai.Analyze(ctx, text, clusterSlugs(s.clusterList())); err == nil {
		clusterExists := false
		for _, cluster := range s.clusterList() { if cluster.Slug == result.Cluster { clusterExists = true; break } }
		if !clusterExists { result.Cluster = fallbackCluster(text) }
		triggers := sanitizeTriggers(result.Triggers)
		if len(triggers) < 3 { triggers = appendUnique(triggers, fallbackTriggers(text)...); triggers = sanitizeTriggers(triggers) }
		return struct { Triggers []string `json:"triggers"`; Cluster string `json:"cluster"` }{Triggers: triggers, Cluster: result.Cluster}
	}
	return fallbackAnalysis(text)
}

func fallbackAnalysis(text string) struct { Triggers []string `json:"triggers"`; Cluster string `json:"cluster"` } {
	triggers := fallbackTriggers(text)
	if len(triggers) > 8 { triggers = triggers[:8] }
	return struct { Triggers []string `json:"triggers"`; Cluster string `json:"cluster"` }{Triggers: triggers, Cluster: fallbackCluster(text)}
}

func fallbackCluster(text string) string {
	lower := strings.ToLower(text)
	keywords := map[string][]string{
		"it": {"програм", "код", "сервер", "баг", "интернет", "нейросет", "сайт", "компьют", "прилож"},
		"relationships": {"муж", "жен", "свидан", "любов", "семь", "тёщ", "девуш", "парень", "секс"},
		"medicine": {"врач", "больниц", "здоров", "аптек", "психолог", "стоматолог", "диет"},
		"work-money": {"работ", "офис", "зарплат", "деньг", "кредит", "начальник", "коллег", "бизнес"},
		"politics": {"налог", "чинов", "государств", "дорог", "жкх", "выбор", "закон", "политик"},
		"study-army": {"школ", "учител", "экзамен", "студент", "арм", "егэ", "военком"},
		"heroes": {"штирлиц", "кино", "фильм", "сказк", "герой", "дракон", "книг", "животн"},
		"dark-philosophy": {"жизн", "смерт", "старост", "похорон", "смысл", "философ", "цинизм"},
	}
	best, bestScore := "puns", 0
	for cluster, terms := range keywords {
		score := 0
		for _, term := range terms { if strings.Contains(lower, term) { score++ } }
		if score > bestScore { best, bestScore = cluster, score }
	}
	return best
}

func fallbackTriggers(text string) []string {
	unique := make([]string, 0, 8)
	for _, token := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) }) {
		if len([]rune(token)) >= 4 { unique = appendUnique(unique, token) }
		if len(unique) >= 8 { break }
	}
	return unique
}

func sanitizeTriggers(values []string) []string {
	out := make([]string, 0, 8)
	for _, value := range values {
		value = strings.TrimSpace(strings.TrimPrefix(value, "#"))
		if value == "" || len([]rune(value)) > 36 { continue }
		out = appendUnique(out, value)
		if len(out) == 8 { break }
	}
	return out
}

func appendUnique(values []string, extras ...string) []string {
	seen := make(map[string]bool, len(values)+len(extras))
	for _, value := range values { seen[strings.ToLower(value)] = true }
	for _, value := range extras {
		value = strings.TrimSpace(value)
		if value == "" || seen[strings.ToLower(value)] { continue }
		seen[strings.ToLower(value)] = true
		values = append(values, value)
	}
	return values
}

func clusterSlugs(clusters []Cluster) []string { values := make([]string, 0, len(clusters)); for _, cluster := range clusters { values = append(values, cluster.Slug) }; return values }

func (s *Server) handleCreateJoke(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok { return }
	var input JokeInput
	if !decodeJSON(w, r, &input) { return }
	input.Text = strings.TrimSpace(input.Text)
	if len([]rune(input.Text)) < 8 || len([]rune(input.Text)) > 1400 { writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Текст шутки должен содержать от 8 до 1400 символов."}); return }
	if exists, err := s.exactJokeTextExists(r.Context(), input.Text, 0); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Не удалось проверить точное совпадение текста."})
		return
	} else if exists {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "Точная копия уже есть. Похожие публикации разрешены."})
		return
	}
	if len(input.Triggers) == 0 { analysis := s.analyze(r.Context(), input.Text); input.Triggers = analysis.Triggers; if input.Cluster == "" { input.Cluster = analysis.Cluster } }
	input.Triggers = sanitizeTriggers(input.Triggers)
	cluster, exists := s.clusters[input.Cluster]
	if !exists { cluster = s.clusters[fallbackCluster(input.Text)] }
	if cluster.Slug == "" { cluster = s.clusters["puns"] }
	document := embeddingText(input.Text, input.Triggers, cluster)
	vector, err := s.ai.Embed(r.Context(), document, false)
	embedding := semanticEmbeddingBytes(vector, err)
	if embedding == nil { vector = nil }
	position := [3]float64{}
	if embedding != nil { position = s.placeCoordinates(vector) }
	joke := Joke{Text: input.Text, Triggers: input.Triggers, Cluster: cluster, Author: Author{ID: strconv.FormatInt(user.ID, 10), Username: user.Username, AvatarURL: user.AvatarURL, Bio: user.Bio}, CreatedAt: time.Now(), PosX: position[0], PosY: position[1], PosZ: position[2], LikesCount: 0, FavoritesCount: 0, IsAdult: input.IsAdult, Embedding: embedding, EmbeddingVersion: embeddingTextVersion, UserID: user.ID}
	if s.db != nil {
		var id int64
		err := s.db.QueryRowContext(r.Context(), `INSERT INTO jokes (user_id,text,triggers,cluster,pos_x,pos_y,pos_z,embedding,embedding_version,is_adult) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) RETURNING id,created_at`, user.ID, joke.Text, joke.Triggers, cluster.Slug, joke.PosX, joke.PosY, joke.PosZ, joke.Embedding, joke.EmbeddingVersion, joke.IsAdult).Scan(&id, &joke.CreatedAt)
		if err != nil { writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Не удалось сохранить шутку."}); return }
		joke.ID = strconv.FormatInt(id, 10)
	} else {
		id := s.newJokeID()
		joke.ID = strconv.FormatInt(id, 10)
	}
	s.cacheJoke(joke)
	s.initializePCABasis()
	s.startMissingEmbeddingReindex()
	// Tell search engines about the new joke, its author and the topic pages.
	paths := []string{"/joke/" + joke.ID, "/cluster/" + url.PathEscape(joke.Cluster.Slug), "/user/" + url.PathEscape(joke.Author.ID)}
	for _, tag := range joke.Triggers { paths = append(paths, "/tag/"+url.PathEscape(tag)) }
	s.notifyIndexNow(paths...)
	writeJSON(w, http.StatusCreated, joke)
}

func (s *Server) handleLike(w http.ResponseWriter, r *http.Request) { s.handleJokeRelation(w, r, "like") }
func (s *Server) handleFavorite(w http.ResponseWriter, r *http.Request) { s.handleJokeRelation(w, r, "favorite") }

func (s *Server) handleJokeRelation(w http.ResponseWriter, r *http.Request, kind string) {
	user, ok := s.requireUser(w, r)
	if !ok { return }
	id := pathID(r)
	if id == 0 { writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Неверный номер шутки."}); return }
	joke, exists := s.getJoke(r.Context(), id)
	if !exists || !canViewJoke(joke, user.canViewAdultJokes()) { writeJSON(w, http.StatusNotFound, map[string]string{"error": "Шутка не найдена."}); return }
	active, err := s.updateRelationDB(r.Context(), user.ID, id, kind)
	if err != nil { if err == sql.ErrNoRows { writeJSON(w, http.StatusNotFound, map[string]string{"error": "Шутка не найдена."}) } else { writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Не удалось сохранить действие."}) }; return }
	joke, _ = s.getJoke(r.Context(), id)
	field := "liked"
	if kind == "favorite" { field = "favorited" }
	writeJSON(w, http.StatusOK, map[string]any{field: active, "likes_count": joke.LikesCount, "favorites_count": joke.FavoritesCount})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	user, ok := s.userFromRequest(r)
	if !ok { writeJSON(w, http.StatusOK, map[string]any{"authenticated": false}); return }
	writeJSON(w, http.StatusOK, map[string]any{"authenticated": true, "user": user})
}

func (s *Server) handleGetPublicUser(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	rawID := strings.TrimSpace(r.PathValue("id"))
	user, ok := s.getPublicUser(r.Context(), rawID)
	if !ok { writeJSON(w, http.StatusNotFound, map[string]string{"error": "Профиль не найден."}); return }
	jokeCount, likesCount := 0, 0
	allowAdult := s.canViewAdultJokes(r)
	if s.db != nil {
		if err := s.db.QueryRowContext(r.Context(), `SELECT count(*), COALESCE(sum(likes_count),0) FROM jokes WHERE user_id=$1 AND ($2::boolean OR is_adult=FALSE)`, user.ID, allowAdult).Scan(&jokeCount, &likesCount); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Не удалось загрузить профиль."}); return
		}
	} else {
		s.mu.RLock()
		for _, joke := range s.jokes {
			if joke.UserID == user.ID && canViewJoke(joke, allowAdult) { jokeCount++; likesCount += joke.LikesCount }
		}
		s.mu.RUnlock()
	}
	profile := struct {
		ID int64 `json:"id"`
		Username string `json:"username"`
		AvatarURL string `json:"avatar_url,omitempty"`
		Bio string `json:"bio,omitempty"`
		CreatedAt time.Time `json:"created_at"`
		JokesCount int `json:"jokes_count"`
		LikesCount int `json:"likes_count"`
	}{ID:user.ID, Username:user.Username, AvatarURL:user.AvatarURL, Bio:user.Bio, CreatedAt:user.CreatedAt, JokesCount:jokeCount, LikesCount:likesCount}
	writeJSON(w, http.StatusOK, map[string]any{"user": profile})
}

func (s *Server) handleOnboardingComplete(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok { return }
	if err := s.onboardingComplete(r.Context(), user.ID); err != nil { writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Не удалось сохранить статус знакомства."}); return }
	writeJSON(w, http.StatusOK, map[string]bool{"onboarding_completed": true})
}

func (s *Server) handleSuggestJokes(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	user, ok := s.requireUser(w, r)
	if !ok { return }
	var input struct { Story string `json:"story"` }
	if !decodeJSON(w, r, &input) { return }
	input.Story = strings.TrimSpace(input.Story)
	if len([]rune(input.Story)) < 12 || len([]rune(input.Story)) > 3500 { writeJSON(w, http.StatusBadRequest, map[string]string{"error": "История должна содержать от 12 до 3500 символов."}); return }
	themes, err := s.ai.ExtractThemes(r.Context(), input.Story)
	if err != nil { themes = fallbackThemes(input.Story) }
	if len(themes) == 0 { themes = fallbackThemes(input.Story) }
	collected := make([]Joke, 0, 12)
	seen := make(map[string]bool)
	for _, theme := range themes {
		result := s.searchWithAdult(r.Context(), theme, "hybrid", user.canViewAdultJokes())
		for _, joke := range append(result.KeywordResults, result.SemanticResults...) {
			if seen[joke.ID] { continue }
			seen[joke.ID] = true
			collected = append(collected, joke)
		}
	}
	if len(collected) == 0 { result := s.searchWithAdult(r.Context(), input.Story, "semantic", user.canViewAdultJokes()); collected = result.SemanticResults }
	if len(collected) > 8 { collected = collected[:8] }
	writeJSON(w, http.StatusOK, map[string]any{"themes": themes, "jokes": collected})
}

func fallbackThemes(story string) []string {
	words := fallbackTriggers(story)
	if len(words) > 3 { words = words[:3] }
	return words
}

func (s *Server) handleGenerateMonologue(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	user, ok := s.requireUser(w, r)
	if !ok { return }
	var input struct {
		Story    string   `json:"story"`
		Style    string   `json:"style"`
		JokeIDs  []string `json:"joke_ids"`
		ScriptID string   `json:"script_id"`
	}
	if !decodeJSON(w, r, &input) { return }
	input.Story = strings.TrimSpace(input.Story)
	if len([]rune(input.Story)) < 12 || len([]rune(input.Story)) > 3500 { writeJSON(w, http.StatusBadRequest, map[string]string{"error": "История должна содержать от 12 до 3500 символов."}); return }
	var validStyle bool
	input.Style, validStyle = normalizeStandupStyle(input.Style)
	if !validStyle { writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Неизвестный стиль подачи."}); return }
	if strings.TrimSpace(s.cfg.DeepSeekAPIKey) == "" { writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Генерация монолога недоступна: настройте DeepSeek API."}); return }

	scriptID := int64(0)
	if input.ScriptID != "" {
		scriptID = parseID(input.ScriptID)
		if scriptID <= 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Неверный идентификатор черновика."})
			return
		}
	}
	selected := make([]Joke, 0, len(input.JokeIDs))
	seenIDs := make(map[int64]bool, len(input.JokeIDs))
	for _, rawID := range input.JokeIDs {
		id := parseID(rawID)
		if id == 0 || seenIDs[id] { continue }
		if joke, ok := s.getJoke(r.Context(), id); ok && canViewJoke(joke, user.canViewAdultJokes()) {
			selected = append(selected, joke)
			seenIDs[id] = true
		}
	}
	selectedIDs := make([]string, 0, len(selected))
	texts := make([]string, 0, len(selected))
	for _, joke := range selected {
		selectedIDs = append(selectedIDs, joke.ID)
		texts = append(texts, joke.Text)
	}
	draft, err := s.updateStandupDraftForGeneration(r.Context(), user.ID, scriptID, input.Story, input.Style, selectedIDs)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "Черновик стендапа не найден или уже сохранён."})
		} else {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Не удалось сохранить историю перед генерацией."})
		}
		return
	}
	if !s.deductCredit(r.Context(), user.ID) { writeJSON(w, http.StatusPaymentRequired, map[string]string{"error": "На балансе нет генераций."}); return }

	flusher, canFlush := w.(http.Flusher)
	started := false
	generated := strings.Builder{}
	writeChunk := func(chunk string) error {
		if !started {
			w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
			w.Header().Set("Cache-Control", "private, no-store, no-transform")
			w.Header().Set("Connection", "keep-alive")
			w.Header().Set("X-Accel-Buffering", "no")
			w.WriteHeader(http.StatusOK)
			started = true
		}
		encoded, _ := json.Marshal(map[string]string{"text": chunk})
		if _, err := fmt.Fprintf(w, "data: %s\n\n", encoded); err != nil { return err }
		if canFlush { flusher.Flush() }
		generated.WriteString(chunk)
		return nil
	}

	generationErr := s.ai.StreamMonologue(r.Context(), input.Story, input.Style, texts, writeChunk)
	if generated.Len() == 0 {
		refundCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		s.refundCredit(refundCtx, user.ID)
		cancel()
	}
	if !started {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "Генерация не началась. Кредит возвращён на баланс."})
		return
	}
	if generated.Len() > 0 {
		persistCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		if err := s.completeStandupGeneration(persistCtx, user.ID, draft.ID, generated.String()); err != nil {
			log.Printf("standup history save failed for user %d script %s: %v", user.ID, draft.ID, err)
		}
		cancel()
	}
	if generationErr != nil {
		if canFlush { _, _ = fmt.Fprintf(w, "event: error\ndata: %s\n\n", `{"error":"Поток был прерван."}`); flusher.Flush() }
	} else {
		_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
		if canFlush { flusher.Flush() }
	}
}

func (s *Server) deductCredit(ctx context.Context, userID int64) bool {
	if s.db != nil {
		var remaining int
		err := s.db.QueryRowContext(ctx, `UPDATE users SET standup_credits = standup_credits - 1 WHERE id = $1 AND standup_credits > 0 RETURNING standup_credits`, userID).Scan(&remaining)
		return err == nil
	}
	s.mu.Lock(); defer s.mu.Unlock()
	user, ok := s.users[userID]
	if !ok || user.StandupCredits <= 0 { return false }
	user.StandupCredits--
	s.users[userID] = user
	return true
}

func (s *Server) refundCredit(ctx context.Context, userID int64) {
	if s.db != nil { _, _ = s.db.ExecContext(ctx, `UPDATE users SET standup_credits = standup_credits + 1 WHERE id = $1`, userID); return }
	s.mu.Lock(); defer s.mu.Unlock()
	if user, ok := s.users[userID]; ok { user.StandupCredits++; s.users[userID] = user }
}

func maxInt(a, b int) int { if a > b { return a }; return b }
