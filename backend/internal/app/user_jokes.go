package app

import (
	"context"
	"net/url"
	"net/http"
	"strconv"
	"strings"
)

func (s *Server) handleUpdateOwnJoke(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	id := pathID(r)
	if id == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Неверный номер шутки."})
		return
	}
	joke, exists := s.getJoke(r.Context(), id)
	if !exists || !canViewJoke(joke, user.canViewAdultJokes()) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "Шутка не найдена."})
		return
	}
	if joke.UserID != user.ID {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "Редактировать можно только собственные публикации."})
		return
	}

	var input struct {
		Text     *string  `json:"text"`
		Cluster  string   `json:"cluster"`
		Triggers []string `json:"triggers"`
		IsAdult  *bool    `json:"is_adult"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	contentChanged := false
	if input.Text != nil {
		text := strings.TrimSpace(*input.Text)
		if len([]rune(text)) < 8 || len([]rune(text)) > 1400 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Текст шутки должен содержать от 8 до 1400 символов."})
			return
		}
		if text != joke.Text {
			if exists, err := s.exactJokeTextExists(r.Context(), text, id); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Не удалось проверить точное совпадение текста."})
				return
			} else if exists {
				writeJSON(w, http.StatusConflict, map[string]string{"error": "Точная копия уже есть. Похожие публикации разрешены."})
				return
			}
		}
		contentChanged = contentChanged || joke.Text != text
		joke.Text = text
	}
	if input.Cluster != "" {
		cluster, ok := s.clusters[input.Cluster]
		if !ok {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Неизвестный кластер."})
			return
		}
		contentChanged = contentChanged || joke.Cluster.Slug != cluster.Slug
		joke.Cluster = cluster
	}
	if input.Triggers != nil {
		triggers := sanitizeTriggers(input.Triggers)
		contentChanged = true
		joke.Triggers = triggers
	}
	if len(joke.Triggers) == 0 {
		analysis := s.analyze(r.Context(), joke.Text)
		joke.Triggers = analysis.Triggers
		contentChanged = true
	}
	if input.IsAdult != nil {
		joke.IsAdult = *input.IsAdult
	}
	if contentChanged {
		s.refreshJokeEmbedding(r.Context(), &joke)
	}

	if s.db != nil {
		result, err := s.db.ExecContext(r.Context(), `UPDATE jokes SET text=$1,triggers=$2,cluster=$3,pos_x=$4,pos_y=$5,pos_z=$6,embedding=$7,embedding_version=$8,is_adult=$9 WHERE id=$10 AND user_id=$11`,
			joke.Text, joke.Triggers, joke.Cluster.Slug, joke.PosX, joke.PosY, joke.PosZ, joke.Embedding, joke.EmbeddingVersion, joke.IsAdult, id, user.ID)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Не удалось сохранить изменения."})
			return
		}
		if affected, _ := result.RowsAffected(); affected == 0 {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "Шутка не найдена."})
			return
		}
	}
	joke.ID = strconv.FormatInt(id, 10)
	s.cacheJoke(joke)
	if contentChanged {
		s.initializePCABasis()
		s.startMissingEmbeddingReindex()
	}
	s.notifyIndexNow("/joke/"+joke.ID, "/cluster/"+url.PathEscape(joke.Cluster.Slug))
	writeJSON(w, http.StatusOK, joke)
}

func (s *Server) refreshJokeEmbedding(ctx context.Context, joke *Joke) {
	document := embeddingText(joke.Text, joke.Triggers, joke.Cluster)
	vector, err := s.ai.Embed(ctx, document, false)
	embedding := semanticEmbeddingBytes(vector, err)
	if embedding == nil {
		vector = hashEmbedding(document)
	}
	position := [3]float64{}
	if embedding != nil {
		position = s.placeCoordinates(vector)
	}
	joke.Embedding = embedding
	joke.EmbeddingVersion = embeddingTextVersion
	joke.PosX, joke.PosY, joke.PosZ = position[0], position[1], position[2]
}
