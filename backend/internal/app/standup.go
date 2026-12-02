package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	defaultStandupHistoryPageSize = 20
	maxStandupHistoryPageSize     = 50
	maxStandupTextLength          = 20000
)

const standupScriptSelect = `
SELECT id, user_id, original_story, style, to_json(used_joke_ids)::text,
       generated_text, is_draft, created_at, updated_at
FROM standup_scripts
`

type standupScriptScanner interface {
	Scan(dest ...any) error
}

func scanStandupScript(row standupScriptScanner) (StandupScript, error) {
	var script StandupScript
	var id, userID int64
	var jokeIDsJSON string
	if err := row.Scan(&id, &userID, &script.Story, &script.Style, &jokeIDsJSON,
		&script.GeneratedText, &script.IsDraft, &script.CreatedAt, &script.UpdatedAt); err != nil {
		return StandupScript{}, err
	}
	var jokeIDs []int64
	if err := json.Unmarshal([]byte(jokeIDsJSON), &jokeIDs); err != nil {
		return StandupScript{}, err
	}
	script.ID = strconv.FormatInt(id, 10)
	script.UserID = userID
	script.JokeIDs = make([]string, 0, len(jokeIDs))
	for _, jokeID := range jokeIDs {
		script.JokeIDs = append(script.JokeIDs, strconv.FormatInt(jokeID, 10))
	}
	return script, nil
}

func normalizeStandupJokeIDs(values []string) ([]string, []int64) {
	ids := make([]string, 0, len(values))
	numericIDs := make([]int64, 0, len(values))
	seen := make(map[int64]bool, len(values))
	for _, value := range values {
		id, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
		if err != nil || id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, strconv.FormatInt(id, 10))
		numericIDs = append(numericIDs, id)
	}
	return ids, numericIDs
}

func normalizeStandupStyle(style string) (string, bool) {
	if style == "" {
		style = "custom"
	}
	switch style {
	case "custom", "carlin", "zhvanetsky", "carter":
		return style, true
	default:
		return "", false
	}
}

func (s *Server) listStandupHistory(ctx context.Context, userID int64, page, limit int) ([]StandupScript, bool, error) {
	if page < 1 {
		page = 1
	}
	if page > 100000 {
		page = 100000
	}
	limit = normalizeJokePageLimit(limit, defaultStandupHistoryPageSize, maxStandupHistoryPageSize)
	if s.db != nil {
		rows, err := s.db.QueryContext(ctx, standupScriptSelect+` WHERE user_id=$1 ORDER BY created_at DESC,id DESC LIMIT $2 OFFSET $3`, userID, limit+1, (page-1)*limit)
		if err != nil {
			return nil, false, err
		}
		defer rows.Close()
		items := make([]StandupScript, 0, limit+1)
		for rows.Next() {
			item, err := scanStandupScript(rows)
			if err != nil {
				return nil, false, err
			}
			items = append(items, item)
		}
		if err := rows.Err(); err != nil {
			return nil, false, err
		}
		hasMore := len(items) > limit
		if hasMore {
			items = items[:limit]
		}
		return items, hasMore, nil
	}

	s.mu.RLock()
	items := make([]StandupScript, 0)
	for _, item := range s.standupScripts {
		if item.UserID == userID {
			item.JokeIDs = append([]string(nil), item.JokeIDs...)
			items = append(items, item)
		}
	}
	s.mu.RUnlock()
	sort.Slice(items, func(i, j int) bool {
		if !items[i].CreatedAt.Equal(items[j].CreatedAt) {
			return items[i].CreatedAt.After(items[j].CreatedAt)
		}
		return parseID(items[i].ID) > parseID(items[j].ID)
	})
	start := (page - 1) * limit
	if start >= len(items) {
		return []StandupScript{}, false, nil
	}
	end := start + limit
	hasMore := end < len(items)
	if end > len(items) {
		end = len(items)
	}
	return items[start:end], hasMore, nil
}

func (s *Server) getStandupDraft(ctx context.Context, userID int64) (StandupScript, bool, error) {
	if s.db != nil {
		item, err := scanStandupScript(s.db.QueryRowContext(ctx, standupScriptSelect+` WHERE user_id=$1 AND is_draft=TRUE`, userID))
		if errors.Is(err, sql.ErrNoRows) {
			return StandupScript{}, false, nil
		}
		return item, err == nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, item := range s.standupScripts {
		if item.UserID == userID && item.IsDraft {
			item.JokeIDs = append([]string(nil), item.JokeIDs...)
			return item, true, nil
		}
	}
	return StandupScript{}, false, nil
}

func (s *Server) saveStandupDraft(ctx context.Context, userID int64, story, style string, jokeIDs []string) (StandupScript, error) {
	cleanIDs, numericIDs := normalizeStandupJokeIDs(jokeIDs)
	if s.db != nil {
		return scanStandupScript(s.db.QueryRowContext(ctx, `
INSERT INTO standup_scripts (user_id,original_story,style,used_joke_ids,generated_text,is_draft)
VALUES ($1,$2,$3,$4,'',TRUE)
ON CONFLICT (user_id) WHERE is_draft=TRUE DO UPDATE SET
    original_story=EXCLUDED.original_story,
    style=EXCLUDED.style,
    used_joke_ids=EXCLUDED.used_joke_ids,
    updated_at=NOW()
RETURNING id,user_id,original_story,style,to_json(used_joke_ids)::text,generated_text,is_draft,created_at,updated_at`,
			userID, story, style, numericIDs))
	}

	now := time.Now().UTC()
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, item := range s.standupScripts {
		if item.UserID == userID && item.IsDraft {
			item.Story = story
			item.Style = style
			item.JokeIDs = cleanIDs
			item.UpdatedAt = now
			s.standupScripts[id] = item
			return item, nil
		}
	}
	id := s.nextStandupScriptID
	s.nextStandupScriptID++
	item := StandupScript{
		ID: strconv.FormatInt(id, 10), UserID: userID, Story: story, Style: style,
		JokeIDs: cleanIDs, IsDraft: true, CreatedAt: now, UpdatedAt: now,
	}
	s.standupScripts[id] = item
	return item, nil
}

func (s *Server) updateStandupDraftForGeneration(ctx context.Context, userID, scriptID int64, story, style string, jokeIDs []string) (StandupScript, error) {
	if scriptID <= 0 {
		return s.saveStandupDraft(ctx, userID, story, style, jokeIDs)
	}
	cleanIDs, numericIDs := normalizeStandupJokeIDs(jokeIDs)
	if s.db != nil {
		return scanStandupScript(s.db.QueryRowContext(ctx, `
UPDATE standup_scripts
SET original_story=$1,style=$2,used_joke_ids=$3,updated_at=NOW()
WHERE id=$4 AND user_id=$5 AND is_draft=TRUE
RETURNING id,user_id,original_story,style,to_json(used_joke_ids)::text,generated_text,is_draft,created_at,updated_at`,
			story, style, numericIDs, scriptID, userID))
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	item, exists := s.standupScripts[scriptID]
	if !exists || item.UserID != userID || !item.IsDraft {
		return StandupScript{}, sql.ErrNoRows
	}
	item.Story = story
	item.Style = style
	item.JokeIDs = cleanIDs
	item.UpdatedAt = time.Now().UTC()
	s.standupScripts[scriptID] = item
	return item, nil
}

func (s *Server) completeStandupGeneration(ctx context.Context, userID int64, scriptID string, generatedText string) error {
	if strings.TrimSpace(generatedText) == "" {
		return nil
	}
	id := parseID(scriptID)
	if id == 0 {
		return sql.ErrNoRows
	}
	if s.db != nil {
		result, err := s.db.ExecContext(ctx, `UPDATE standup_scripts SET generated_text=$1,is_draft=FALSE,updated_at=NOW() WHERE id=$2 AND user_id=$3 AND is_draft=TRUE`, generatedText, id, userID)
		if err != nil {
			return err
		}
		if affected, _ := result.RowsAffected(); affected == 0 {
			return sql.ErrNoRows
		}
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	item, exists := s.standupScripts[id]
	if !exists || item.UserID != userID || !item.IsDraft {
		return sql.ErrNoRows
	}
	item.GeneratedText = generatedText
	item.IsDraft = false
	item.UpdatedAt = time.Now().UTC()
	s.standupScripts[id] = item
	return nil
}

func (s *Server) updateStandupGeneratedText(ctx context.Context, userID, scriptID int64, generatedText string) error {
	if s.db != nil {
		result, err := s.db.ExecContext(ctx, `UPDATE standup_scripts SET generated_text=$1,updated_at=NOW() WHERE id=$2 AND user_id=$3 AND is_draft=FALSE`, generatedText, scriptID, userID)
		if err != nil {
			return err
		}
		if affected, _ := result.RowsAffected(); affected == 0 {
			return sql.ErrNoRows
		}
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	item, exists := s.standupScripts[scriptID]
	if !exists || item.UserID != userID || item.IsDraft {
		return sql.ErrNoRows
	}
	item.GeneratedText = generatedText
	item.UpdatedAt = time.Now().UTC()
	s.standupScripts[scriptID] = item
	return nil
}

func (s *Server) handleStandupHistory(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	if page > 100000 {
		page = 100000
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	items, hasMore, err := s.listStandupHistory(r.Context(), user.ID, page, limit)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Не удалось загрузить историю стендапов."})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"scripts": items, "has_more": hasMore, "page": maxInt(page, 1)})
}

func (s *Server) handleGetStandupDraft(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	item, exists, err := s.getStandupDraft(r.Context(), user.ID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Не удалось загрузить черновик стендапа."})
		return
	}
	if !exists {
		writeJSON(w, http.StatusOK, map[string]any{"script": nil})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"script": item})
}

func (s *Server) handleSaveStandupDraft(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	var input struct {
		Story   string   `json:"story"`
		Style   string   `json:"style"`
		JokeIDs []string `json:"joke_ids"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	input.Story = strings.TrimSpace(input.Story)
	if len([]rune(input.Story)) < 1 || len([]rune(input.Story)) > 3500 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Черновик должен содержать от 1 до 3500 символов."})
		return
	}
	var valid bool
	input.Style, valid = normalizeStandupStyle(input.Style)
	if !valid {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Неизвестный стиль подачи."})
		return
	}
	item, err := s.saveStandupDraft(r.Context(), user.ID, input.Story, input.Style, input.JokeIDs)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Не удалось сохранить черновик стендапа."})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"script": item})
}

func (s *Server) handleUpdateStandupScript(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	id := pathID(r)
	if id == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Неверный номер стендапа."})
		return
	}
	var input struct {
		GeneratedText *string `json:"generated_text"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	if input.GeneratedText == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Укажите текст сгенерированного стендапа."})
		return
	}
	text := strings.TrimSpace(*input.GeneratedText)
	if len([]rune(text)) < 1 || len([]rune(text)) > maxStandupTextLength {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Текст стендапа должен содержать от 1 до 20000 символов."})
		return
	}
	if err := s.updateStandupGeneratedText(r.Context(), user.ID, id, text); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "Сохранённый стендап не найден."})
		} else {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Не удалось сохранить изменения стендапа."})
		}
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
