package app

import (
	"context"
	"database/sql"
	"encoding/csv"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const maxCSVBytes = 10 << 20
const importRate = 15

type csvJoke struct { sourceID, text string; triggers []string; cluster string; isAdult bool }

func (s *Server) handleCSVImport(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok { return }
	if user.Role != "admin" { writeJSON(w, http.StatusForbidden, map[string]string{"error": "Импорт доступен только роли администратора."}); return }
	r.Body = http.MaxBytesReader(w, r.Body, maxCSVBytes+1<<20)
	if err := r.ParseMultipartForm(maxCSVBytes); err != nil { writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Не удалось прочитать CSV-файл размером до 10 МБ."}); return }
	file, header, err := r.FormFile("file")
	if err != nil { writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Выберите CSV-файл."}); return }
	defer file.Close()
	if header.Size > maxCSVBytes { writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "Размер CSV не должен превышать 10 МБ."}); return }
	reader := csv.NewReader(io.LimitReader(file, maxCSVBytes+1))
	reader.Comma = ';'
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true
	rows, err := reader.ReadAll()
	if err != nil { writeJSON(w, http.StatusBadRequest, map[string]string{"error": "CSV повреждён. Проверьте разделитель «;» и кодировку UTF-8."}); return }
	if len(rows) == 0 { writeJSON(w, http.StatusBadRequest, map[string]string{"error": "В файле нет строк для импорта."}); return }
	items, err := parseCSVJokes(rows)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if len(items) > 50000 { writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "В одном задании допускается не более 50 000 строк."}); return }
	if len(items) == 0 { writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Не нашлось строк с колонками id;text;triggers;cluster."}); return }
	jobID, err := newIdempotenceKey()
	if err != nil { writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Не удалось создать задание импорта."}); return }
	status := &ImportStatus{ID: jobID, Filename: header.Filename, Status: "queued", TotalRows: len(items), CreatedAt: time.Now()}
	if s.db != nil {
		var dbID int64
		if err := s.db.QueryRowContext(r.Context(), `INSERT INTO import_jobs (user_id,filename,status,total_rows) VALUES ($1,$2,$3,$4) RETURNING id`, user.ID, header.Filename, status.Status, status.TotalRows).Scan(&dbID); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Не удалось создать задание импорта."})
			return
		}
		jobID = strconv.FormatInt(dbID, 10)
		status.ID = jobID
	}
	s.mu.Lock(); s.imports[jobID] = status; s.mu.Unlock()
	go s.processCSVImport(context.Background(), jobID, user, items)
	writeJSON(w, http.StatusAccepted, map[string]any{"job_id": jobID, "status": "queued", "total_rows": len(items)})
}

type csvColumns struct {
	sourceID int
	text     int
	triggers int
	cluster  int
	isAdult  int
}

func parseCSVJokes(rows [][]string) ([]csvJoke, error) {
	if len(rows) == 0 {
		return nil, nil
	}
	columns := csvColumns{sourceID: 0, text: 1, triggers: 2, cluster: 3, isAdult: -1}
	start := 0
	if header, recognized, err := parseCSVHeader(rows[0]); recognized {
		if err != nil {
			return nil, err
		}
		columns = header
		start = 1
	}

	items := make([]csvJoke, 0, len(rows)-start)
	for rowIndex, fields := range rows[start:] {
		if columns.text >= len(fields) || columns.cluster >= len(fields) {
			continue
		}
		text := strings.TrimSpace(csvField(fields, columns.text))
		if text == "" || len([]rune(text)) > 1400 {
			continue
		}
		isAdult, err := parseCSVAdultFlag(csvField(fields, columns.isAdult))
		if err != nil {
			return nil, fmt.Errorf("Строка %d: колонка is_adult должна содержать true или false.", rowIndex+start+1)
		}
		items = append(items, csvJoke{
			sourceID: strings.TrimSpace(csvField(fields, columns.sourceID)),
			text:     text,
			triggers: parseCSVTriggers(csvField(fields, columns.triggers)),
			cluster:  strings.TrimSpace(csvField(fields, columns.cluster)),
			isAdult:  isAdult,
		})
	}
	return items, nil
}

func parseCSVAdultFlag(value string) (bool, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return false, nil
	}
	return strconv.ParseBool(value)
}

func parseCSVHeader(fields []string) (csvColumns, bool, error) {
	columns := csvColumns{sourceID: -1, text: -1, triggers: -1, cluster: -1, isAdult: -1}
	recognized := false
	for index, field := range fields {
		header := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(field), "\ufeff")))
		switch header {
		case "id":
			columns.sourceID = index
			recognized = true
		case "text":
			columns.text = index
			recognized = true
		case "triggers":
			columns.triggers = index
			recognized = true
		case "cluster":
			columns.cluster = index
			recognized = true
		case "is_adult":
			columns.isAdult = index
			recognized = true
		}
	}
	if !recognized {
		return csvColumns{}, false, nil
	}
	if columns.text < 0 || columns.cluster < 0 {
		return csvColumns{}, true, fmt.Errorf("Заголовок CSV должен содержать колонки text и cluster.")
	}
	return columns, true, nil
}

func csvField(fields []string, index int) string {
	if index < 0 || index >= len(fields) {
		return ""
	}
	return fields[index]
}

func parseCSVTriggers(value string) []string {
	parts := strings.FieldsFunc(value, func(r rune) bool { return r == ',' || r == '|' || r == '#' })
	return sanitizeTriggers(parts)
}

func (s *Server) processCSVImport(ctx context.Context, jobID string, user User, items []csvJoke) {
	s.setImportStatus(jobID, "processing", "")
	ticker := time.NewTicker(time.Second / importRate)
	defer ticker.Stop()
	failureCount := 0
	exactDuplicateCount := 0
	embeddingFailureCount := 0
	firstEmbeddingError := ""
	importErrors := make([]string, 0, 5)
	updateProcessed := func(processed int) {
		s.mu.Lock()
		if status := s.imports[jobID]; status != nil { status.Processed = processed }
		s.mu.Unlock()
		if s.db != nil && processed%10 == 0 {
			_, _ = s.db.ExecContext(ctx, `UPDATE import_jobs SET processed_rows=$1 WHERE id=$2`, processed, parseID(jobID))
		}
	}

	for index, item := range items {
		<-ticker.C
		exists, checkErr := s.exactJokeTextExists(ctx, item.text, 0)
		if checkErr != nil {
			failureCount++
			if len(importErrors) < cap(importErrors) { importErrors = append(importErrors, fmt.Sprintf("Строка %d: не удалось проверить точное совпадение: %v", index+1, checkErr)) }
			updateProcessed(index + 1)
			continue
		}
		if exists {
			exactDuplicateCount++
			updateProcessed(index + 1)
			continue
		}

		clusterSlug := resolveClusterSlug(item.cluster, s.clusterList())
		triggers := item.triggers
		if len(triggers) < 3 {
			analysis := s.analyze(ctx, item.text)
			triggers = appendUnique(triggers, analysis.Triggers...)
			if clusterSlug == "" { clusterSlug = analysis.Cluster }
		}
		if clusterSlug == "" { clusterSlug = fallbackCluster(item.text) }
		cluster, ok := s.clusters[clusterSlug]
		if !ok { cluster = s.clusters["puns"] }
		if len(triggers) == 0 { triggers = fallbackTriggers(item.text) }
		document := embeddingText(item.text, triggers, cluster)
		vector, err := s.ai.Embed(ctx, document, false)
		embedding := semanticEmbeddingBytes(vector, err)
		if embedding == nil {
			embeddingFailureCount++
			if err != nil {
				log.Printf("CSV import %s row %d: Yandex embedding failed: %v", jobID, index+1, err)
				if firstEmbeddingError == "" { firstEmbeddingError = err.Error() }
			} else {
				const invalidEmbeddingWarning = "Yandex returned an empty or invalid embedding"
				log.Printf("CSV import %s row %d: %s", jobID, index+1, invalidEmbeddingWarning)
				if firstEmbeddingError == "" { firstEmbeddingError = invalidEmbeddingWarning }
			}
			vector = nil
		}
		position := [3]float64{}
		if embedding != nil { position = s.placeCoordinates(vector) }
		joke, saveErr := s.importJoke(ctx, user, item.text, triggers, cluster, embedding, position, item.isAdult)
		if saveErr != nil {
			failureCount++
			if len(importErrors) < cap(importErrors) { importErrors = append(importErrors, fmt.Sprintf("Строка %d: %v", index+1, saveErr)) }
		} else { s.cacheJoke(joke) }
		updateProcessed(index + 1)
	}

	finalStatus, statusMessage := "completed", ""
	if failureCount > 0 {
		statusMessage = fmt.Sprintf("Не сохранено строк: %d. %s", failureCount, strings.Join(importErrors, "; "))
		if failureCount > len(importErrors) { statusMessage += fmt.Sprintf("; и ещё %d ошибок", failureCount-len(importErrors)) }
		if failureCount == len(items) { finalStatus = "failed" }
	}
	if exactDuplicateCount > 0 {
		if statusMessage != "" { statusMessage += " " }
		statusMessage += fmt.Sprintf("Пропущено строк с полностью совпадающим текстом: %d.", exactDuplicateCount)
	}
	if embeddingFailureCount > 0 {
		log.Printf("CSV import %s: no semantic embedding available for %d rows; first Yandex error: %s", jobID, embeddingFailureCount, firstEmbeddingError)
		if statusMessage != "" { statusMessage += " " }
		statusMessage += fmt.Sprintf("Внимание: для %d строк не удалось получить пригодный Yandex-вектор; смысловой поиск может быть ограничен до переиндексации.", embeddingFailureCount)
	}
	if _, err := s.recompute3DCoordinates(ctx); err != nil {
		log.Printf("CSV import %s: 3D PCA recompute failed: %v", jobID, err)
		if statusMessage != "" { statusMessage += " " }
		statusMessage += fmt.Sprintf("Не удалось пересчитать координаты 3D-карты: %v", err)
	}
	s.startMissingEmbeddingReindex()
	s.setImportStatus(jobID, finalStatus, statusMessage)
	if s.db != nil { _, _ = s.db.ExecContext(ctx, `UPDATE import_jobs SET status=$1, processed_rows=$2, error_text=$3, finished_at=NOW() WHERE id=$4`, finalStatus, len(items), statusMessage, parseID(jobID)) }
}

var legacyClusterSlugs = map[string]string{
	"каламбуры и игра слов": "puns",
	"it и программисты": "it",
	"отношения, семья и секс": "relationships",
	"врачи и здоровье": "medicine",
	"работа, деньги и офис": "work-money",
	"политика, общество и законы": "politics",
	"школа, студенты и армия": "study-army",
	"кино, герои и фольклор": "heroes",
	"черный юмор и философия": "dark-philosophy",
}

func resolveClusterSlug(raw string, clusters []Cluster) string {
	value := strings.ToLower(strings.TrimSpace(raw))
	for _, cluster := range clusters {
		if value == strings.ToLower(cluster.Slug) || value == strings.ToLower(cluster.Name) { return cluster.Slug }
	}
	if legacySlug := legacyClusterSlugs[value]; legacySlug != "" {
		for _, cluster := range clusters { if cluster.Slug == legacySlug { return legacySlug } }
	}
	return ""
}

func (s *Server) importJoke(ctx context.Context, user User, text string, triggers []string, cluster Cluster, embedding []byte, position [3]float64, isAdult bool) (Joke, error) {
	joke := Joke{Text: text, Triggers: triggers, Cluster: cluster, Author: Author{ID: strconv.FormatInt(user.ID, 10), Username: user.Username, AvatarURL: user.AvatarURL}, UserID: user.ID, CreatedAt: time.Now(), PosX: position[0], PosY: position[1], PosZ: position[2], Embedding: embedding, EmbeddingVersion: embeddingTextVersion, IsAdult: isAdult}
	if s.db != nil {
		var id int64
		if err := s.db.QueryRowContext(ctx, `INSERT INTO jokes (user_id,text,triggers,cluster,pos_x,pos_y,pos_z,embedding,embedding_version,is_adult) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) RETURNING id,created_at`, user.ID, text, triggers, cluster.Slug, position[0], position[1], position[2], joke.Embedding, joke.EmbeddingVersion, joke.IsAdult).Scan(&id, &joke.CreatedAt); err != nil { return Joke{}, err }
		joke.ID = strconv.FormatInt(id, 10)
	} else { joke.ID = strconv.FormatInt(s.newJokeID(), 10) }
	return joke, nil
}

func (s *Server) setImportStatus(jobID, state, message string) {
	s.mu.Lock()
	if status := s.imports[jobID]; status != nil { status.Status = state; status.Error = message }
	s.mu.Unlock()
}

func (s *Server) handleImportStatus(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok { return }
	if user.Role != "admin" { writeJSON(w, http.StatusForbidden, map[string]string{"error": "Недостаточно прав."}); return }
	jobID := r.PathValue("id")
	s.mu.RLock(); status := s.imports[jobID]; var copyStatus ImportStatus; if status != nil { copyStatus = *status }; s.mu.RUnlock()
	if status != nil { writeJSON(w, http.StatusOK, copyStatus); return }
	if s.db != nil {
		var result ImportStatus
		id, _ := strconv.ParseInt(jobID, 10, 64)
		err := s.db.QueryRowContext(r.Context(), `SELECT id::text,filename,status,total_rows,processed_rows,error_text,created_at FROM import_jobs WHERE id=$1`, id).Scan(&result.ID,&result.Filename,&result.Status,&result.TotalRows,&result.Processed,&result.Error,&result.CreatedAt)
		if err == nil { writeJSON(w, http.StatusOK, result); return }
		if err != sql.ErrNoRows { writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Не удалось получить статус импорта."}); return }
	}
	writeJSON(w, http.StatusNotFound, map[string]string{"error": "Задание импорта не найдено."})
}
