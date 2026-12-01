package app

import (
	"encoding/csv"
	"fmt"
	"io"
	"log"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

var jokeCSVExportColumns = []string{"id", "text", "triggers", "cluster", "is_adult", "created_at"}

func (s *Server) handleAdminExportCSV(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	if _, ok := s.requireAdmin(w, r); !ok {
		return
	}

	if s.db != nil {
		rows, err := s.db.QueryContext(r.Context(), jokeSelect+` ORDER BY j.created_at DESC, j.id DESC`)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Не удалось подготовить CSV-выгрузку шуток."})
			return
		}
		defer rows.Close()

		writer, err := startJokeCSVResponse(w)
		if err != nil {
			log.Printf("admin joke CSV export: write response header: %v", err)
			return
		}
		for rows.Next() {
			joke, scanErr := scanJoke(rows)
			if scanErr != nil {
				writer.Flush()
				log.Printf("admin joke CSV export: scan row: %v", scanErr)
				return
			}
			if writeErr := writeJokeCSVRecord(writer, joke); writeErr != nil {
				writer.Flush()
				log.Printf("admin joke CSV export: write row: %v", writeErr)
				return
			}
		}
		if err := rows.Err(); err != nil {
			writer.Flush()
			log.Printf("admin joke CSV export: read rows: %v", err)
			return
		}
		writer.Flush()
		if err := writer.Error(); err != nil {
			log.Printf("admin joke CSV export: flush response: %v", err)
		}
		return
	}

	s.mu.RLock()
	jokes := make([]Joke, 0, len(s.jokes))
	for _, joke := range s.jokes {
		jokes = append(jokes, joke)
	}
	s.mu.RUnlock()
	sort.Slice(jokes, func(i, j int) bool {
		if !jokes[i].CreatedAt.Equal(jokes[j].CreatedAt) {
			return jokes[i].CreatedAt.After(jokes[j].CreatedAt)
		}
		return parseID(jokes[i].ID) > parseID(jokes[j].ID)
	})

	writer, err := startJokeCSVResponse(w)
	if err != nil {
		log.Printf("admin joke CSV export: write response header: %v", err)
		return
	}
	for _, joke := range jokes {
		if err := writeJokeCSVRecord(writer, joke); err != nil {
			writer.Flush()
			log.Printf("admin joke CSV export: write row: %v", err)
			return
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		log.Printf("admin joke CSV export: flush response: %v", err)
	}
}

func startJokeCSVResponse(w http.ResponseWriter) (*csv.Writer, error) {
	filename := "jokegalaxy-jokes-" + time.Now().UTC().Format("20060102-150405") + ".csv"
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	if _, err := io.WriteString(w, "\uFEFF"); err != nil {
		return nil, err
	}
	writer := csv.NewWriter(w)
	writer.Comma = ';'
	writer.UseCRLF = true
	if err := writer.Write(jokeCSVExportColumns); err != nil {
		return nil, err
	}
	return writer, nil
}

func writeJokeCSVRecord(writer *csv.Writer, joke Joke) error {
	triggers := strings.Join(joke.Triggers, "|")
	return writer.Write([]string{
		joke.ID,
		spreadsheetSafeCSVCell(joke.Text),
		spreadsheetSafeCSVCell(triggers),
		spreadsheetSafeCSVCell(joke.Cluster.Slug),
		strconv.FormatBool(joke.IsAdult),
		joke.CreatedAt.UTC().Format(time.RFC3339Nano),
	})
}

// Prefix formula-like untrusted values so opening the export in spreadsheet
// software cannot execute joke text or trigger values as formulas.
func spreadsheetSafeCSVCell(value string) string {
	trimmed := strings.TrimLeftFunc(value, unicode.IsSpace)
	if trimmed == "" {
		return value
	}
	firstFormulaRune, _ := utf8.DecodeRuneInString(trimmed)
	firstRune, _ := utf8.DecodeRuneInString(value)
	if strings.ContainsRune("=+-@", firstFormulaRune) || strings.ContainsRune("\t\r\n", firstRune) {
		return "'" + value
	}
	return value
}
