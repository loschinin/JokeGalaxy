package app

import (
	"fmt"
	"net/url"
	"net/http"
	"strconv"
	"strings"
	"time"
)

func (s *Server) requireAdmin(w http.ResponseWriter, r *http.Request) (User, bool) {
	user, ok := s.requireUser(w, r)
	if !ok { return User{}, false }
	if user.Role != "admin" { writeJSON(w, http.StatusForbidden, map[string]string{"error": "Действие доступно только роли администратора."}); return User{}, false }
	return user, true
}

func (s *Server) handleAdminRecompute3D(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAdmin(w, r); !ok { return }
	count, err := s.recompute3DCoordinates(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Не удалось пересчитать координаты 3D-карты."})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"reprojected": count, "scale": pcaCoordinateScale})
}

func (s *Server) handleAdminJokes(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	if _, ok := s.requireAdmin(w, r); !ok { return }
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 { page = 1 }
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit < 1 || limit > 100 { limit = 30 }
	searchTerms := adminJokeSearchTerms(r.URL.Query().Get("q"))

	if s.db != nil {
		args := make([]any, 0, len(searchTerms)+2)
		conditions := make([]string, 0, len(searchTerms))
		for _, term := range searchTerms {
			args = append(args, term)
			conditions = append(conditions, fmt.Sprintf("position($%d in lower(j.text)) > 0", len(args)))
		}
		query := jokeSelect
		if len(conditions) > 0 { query += " WHERE " + strings.Join(conditions, " AND ") }
		args = append(args, limit+1, (page-1)*limit)
		query += fmt.Sprintf(" ORDER BY j.created_at DESC, j.id DESC LIMIT $%d OFFSET $%d", len(args)-1, len(args))
		items, err := s.queryJokes(r.Context(), query, args...)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Не удалось загрузить очередь шуток."})
			return
		}
		more := len(items) > limit
		if more { items = items[:limit] }
		writeJSON(w, http.StatusOK, map[string]any{"jokes": items, "has_more": more, "page": page})
		return
	}

	s.mu.RLock()
	items := make([]Joke, 0, len(s.jokes))
	for _, joke := range s.jokes {
		if matchesAdminJokeSearch(joke.Text, searchTerms) { items = append(items, joke) }
	}
	s.mu.RUnlock()
	sortJokes(items, "newest")
	start := (page - 1) * limit
	if start >= len(items) {
		writeJSON(w, http.StatusOK, map[string]any{"jokes": []Joke{}, "has_more": false, "page": page})
		return
	}
	end := start + limit + 1
	if end > len(items) { end = len(items) }
	batch := items[start:end]
	more := len(batch) > limit
	if more { batch = batch[:limit] }
	writeJSON(w, http.StatusOK, map[string]any{"jokes": batch, "has_more": more, "page": page})
}

func adminJokeSearchTerms(query string) []string {
	fields := words(strings.TrimSpace(query))
	if len(fields) > 8 { fields = fields[:8] }
	return fields
}

func matchesAdminJokeSearch(text string, terms []string) bool {
	text = strings.ToLower(text)
	for _, term := range terms {
		if !strings.Contains(text, term) { return false }
	}
	return true
}

func (s *Server) handleAdminUpdateJoke(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	if _, ok := s.requireAdmin(w,r); !ok { return }
	id:=pathID(r); if id==0 { writeJSON(w,http.StatusBadRequest,map[string]string{"error":"Неверный номер шутки."}); return }
	var input struct { Text string `json:"text"`; Cluster string `json:"cluster"`; Triggers []string `json:"triggers"`; IsAdult *bool `json:"is_adult"` }
	if !decodeJSON(w,r,&input) { return }
	joke, exists := s.getJoke(r.Context(),id); if !exists { writeJSON(w,http.StatusNotFound,map[string]string{"error":"Шутка не найдена."}); return }
	if text := strings.TrimSpace(input.Text); text != "" {
		if text != joke.Text {
			if exists, err := s.exactJokeTextExists(r.Context(), text, id); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Не удалось проверить точное совпадение текста."})
				return
			} else if exists {
				writeJSON(w, http.StatusConflict, map[string]string{"error": "Точная копия уже есть. Похожие публикации разрешены."})
				return
			}
		}
		joke.Text = text
	}
	if input.Cluster!="" { if cluster,ok:=s.clusters[input.Cluster]; ok { joke.Cluster=cluster } else { writeJSON(w,http.StatusBadRequest,map[string]string{"error":"Неизвестный кластер."}); return } }
	if input.Triggers!=nil { joke.Triggers=sanitizeTriggers(input.Triggers) }
	if len(joke.Triggers)==0 { analysis:=s.analyze(r.Context(),joke.Text); joke.Triggers=analysis.Triggers }
	if input.IsAdult!=nil { joke.IsAdult=*input.IsAdult }
	s.refreshJokeEmbedding(r.Context(), &joke)
	if s.db!=nil {
		_,err:=s.db.ExecContext(r.Context(),`UPDATE jokes SET text=$1,triggers=$2,cluster=$3,pos_x=$4,pos_y=$5,pos_z=$6,embedding=$7,embedding_version=$8,is_adult=$9 WHERE id=$10`,joke.Text,joke.Triggers,joke.Cluster.Slug,joke.PosX,joke.PosY,joke.PosZ,joke.Embedding,joke.EmbeddingVersion,joke.IsAdult,id)
		if err!=nil { writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"Не удалось сохранить изменения."}); return }
	}
	joke.ID=strconv.FormatInt(id,10)
	s.cacheJoke(joke)
	s.initializePCABasis()
	s.startMissingEmbeddingReindex()
	s.notifyIndexNow("/joke/"+joke.ID, "/cluster/"+url.PathEscape(joke.Cluster.Slug))
	writeJSON(w,http.StatusOK,joke)
}

func (s *Server) handleAdminDeleteJoke(w http.ResponseWriter,r *http.Request) {
	if _,ok:=s.requireAdmin(w,r); !ok { return }
	id:=pathID(r); if id==0 { writeJSON(w,http.StatusBadRequest,map[string]string{"error":"Неверный номер шутки."}); return }
	if s.db!=nil {
		result,err:=s.db.ExecContext(r.Context(),`DELETE FROM jokes WHERE id=$1`,id)
		if err!=nil { writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"Не удалось удалить шутку."}); return }
		count,_:=result.RowsAffected(); if count==0 { writeJSON(w,http.StatusNotFound,map[string]string{"error":"Шутка не найдена."}); return }
	}
	s.mu.Lock(); delete(s.jokes,id); delete(s.vectors,id); delete(s.coordinates,id); s.pcaDataVersion++
	for relation:=range s.likes { if relation.JokeID==id { delete(s.likes,relation) } }
	for relation:=range s.favorites { if relation.JokeID==id { delete(s.favorites,relation) } }
	s.mu.Unlock()
	writeJSON(w,http.StatusOK,map[string]bool{"deleted":true})
}

func (s *Server) handleAdminPayments(w http.ResponseWriter,r *http.Request) {
	if _,ok:=s.requireAdmin(w,r); !ok { return }
	if s.db==nil { writeJSON(w,http.StatusOK,map[string]any{"payments":[]any{}}); return }
	rows,err:=s.db.QueryContext(r.Context(),`SELECT p.id,p.user_id,u.username,p.package_code,p.credits_amount,p.amount_rub,p.status,p.created_at,p.paid_at FROM payments p JOIN users u ON u.id=p.user_id ORDER BY p.created_at DESC LIMIT 100`)
	if err!=nil { writeJSON(w,http.StatusInternalServerError,map[string]string{"error":"Не удалось загрузить платежи."}); return }
	defer rows.Close()
	type paymentRow struct { ID int64 `json:"id"`; UserID int64 `json:"user_id"`; Username string `json:"username"`; Package string `json:"package_code"`; Credits int `json:"credits_amount"`; Amount float64 `json:"amount_rub"`; Status string `json:"status"`; CreatedAt time.Time `json:"created_at"`; PaidAt *time.Time `json:"paid_at,omitempty"` }
	items:=make([]paymentRow,0,32)
	for rows.Next() { var item paymentRow; if rows.Scan(&item.ID,&item.UserID,&item.Username,&item.Package,&item.Credits,&item.Amount,&item.Status,&item.CreatedAt,&item.PaidAt)==nil { items=append(items,item) } }
	writeJSON(w,http.StatusOK,map[string]any{"payments":items})
}
