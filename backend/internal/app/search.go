package app

import (
	"context"
	"fmt"
	"log"
	"math"
	"sort"
	"strings"
	"time"
	"unicode"
)

func (s *Server) search(ctx context.Context, query, mode string) SearchResponse {
	return s.searchWithAdult(ctx, query, mode, false)
}

func (s *Server) searchWithAdult(ctx context.Context, query, mode string, allowAdult bool) SearchResponse {
	query = strings.TrimSpace(query)
	mode = normalizeMode(mode)
	response := SearchResponse{KeywordResults: []Joke{}, SemanticResults: []Joke{}, Results: []Joke{}, Query: query, Mode: mode}
	if query == "" { return response }
	if mode == "hybrid" || mode == "text" { response.KeywordResults = s.keywordSearchWithAdult(ctx, query, 24, allowAdult) }
	if mode == "hybrid" || mode == "semantic" {
		excluded := make(map[string]bool, len(response.KeywordResults))
		for _, joke := range response.KeywordResults { excluded[joke.ID] = true }
		semantic, err := s.semanticSearchWithAdult(ctx, query, excluded, 24, allowAdult)
		if err != nil {
			log.Printf("semantic query embedding failed: %v", err)
			response.SemanticFallback = true
			if mode == "semantic" { response.SemanticResults = s.keywordSearchWithAdult(ctx, query, 24, allowAdult) }
			if s.hasMissingSemanticVectors() { s.startMissingEmbeddingReindex() }
		} else {
			response.SemanticResults = semantic
			if mode == "semantic" {
				lexical := s.keywordSearchWithAdult(ctx, query, 24, allowAdult)
				response.SemanticResults = mergeDirectMatches(query, response.SemanticResults, lexical, 24)
			}
			if s.hasMissingSemanticVectors() {
				response.SemanticFallback = true
				s.startMissingEmbeddingReindex()
			}
		}
	}
	response.Results = append(response.Results, response.KeywordResults...)
	response.Results = append(response.Results, response.SemanticResults...)
	return response
}

func mergeDirectMatches(query string, semantic, lexical []Joke, limit int) []Joke {
	if limit <= 0 { return []Joke{} }
	results := make([]Joke, 0, min(limit, len(semantic)+len(lexical)))
	seen := make(map[string]bool, len(semantic)+len(lexical))
	for _, joke := range lexical {
		relevance, direct := directKeywordRelevance(query, joke)
		if !direct || seen[joke.ID] { continue }
		joke.Relevance = relevance
		results = append(results, joke)
		seen[joke.ID] = true
		if len(results) == limit { break }
	}
	if len(results) < limit {
		for _, joke := range semantic {
			if seen[joke.ID] { continue }
			results = append(results, joke)
			seen[joke.ID] = true
			if len(results) == limit { break }
		}
	}
	sort.SliceStable(results, func(i, j int) bool { return results[i].Relevance > results[j].Relevance })
	return results
}

func directKeywordRelevance(query string, joke Joke) (float64, bool) {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" { return 0, false }
	text := strings.ToLower(joke.Text)
	if strings.Contains(text, query) { return 1, true }
	for _, token := range words(query) {
		if len([]rune(token)) < 2 { continue }
		if strings.Contains(text, token) { return .99, true }
		for _, trigger := range joke.Triggers {
			trigger = strings.ToLower(strings.TrimSpace(trigger))
			if trigger == "" { continue }
			if trigger == token || strings.Contains(trigger, token) || strings.Contains(token, trigger) { return .98, true }
		}
	}
	return 0, false
}

func normalizeMode(mode string) string {
	switch mode { case "text", "semantic": return mode; default: return "hybrid" }
}

func (s *Server) keywordSearch(ctx context.Context, query string, limit int) []Joke {
	return s.keywordSearchWithAdult(ctx, query, limit, false)
}

func (s *Server) keywordSearchWithAdult(ctx context.Context, query string, limit int, allowAdult bool) []Joke {
	if s.db != nil {
		const sqlQuery = `
` + jokeSelect + `
WHERE j.is_duplicate = FALSE AND ($3::boolean OR j.is_adult = FALSE) AND (
    j.search_tsv @@ websearch_to_tsquery('russian', $1)
    OR j.text % $1
    OR j.text ILIKE '%' || $1 || '%'
    OR EXISTS (SELECT 1 FROM unnest(j.triggers) AS tag WHERE tag ILIKE '%' || $1 || '%')
)
ORDER BY (ts_rank_cd(j.search_tsv, websearch_to_tsquery('russian', $1)) * 4 + similarity(j.text, $1)) DESC,
         j.likes_count DESC
LIMIT $2`
		items, err := s.queryJokes(ctx, sqlQuery, query, limit, allowAdult)
		if err == nil {
			for index := range items {
				items[index].Relevance = lexicalRelevance(query, items[index])
			}
			return items
		}
	}

	s.mu.RLock()
	items := make([]Joke, 0, len(s.jokes))
	for _, joke := range s.jokes {
		if joke.IsDuplicate || (joke.IsAdult && !allowAdult) { continue }
		score := lexicalRelevance(query, joke)
		if score <= 0 { continue }
		joke.Relevance = score
		items = append(items, joke)
	}
	s.mu.RUnlock()
	sort.Slice(items, func(i, j int) bool {
		if items[i].Relevance == items[j].Relevance { return items[i].LikesCount > items[j].LikesCount }
		return items[i].Relevance > items[j].Relevance
	})
	if len(items) > limit { items = items[:limit] }
	return items
}

func lexicalRelevance(query string, joke Joke) float64 {
	queryLower := strings.ToLower(query)
	textLower := strings.ToLower(joke.Text)
	if strings.Contains(textLower, queryLower) { return .99 }
	score := 0.0
	for _, token := range words(query) {
		if len([]rune(token)) < 2 { continue }
		if strings.Contains(textLower, token) { score += .22 }
		for _, trigger := range joke.Triggers {
			if strings.Contains(strings.ToLower(trigger), token) || strings.Contains(token, strings.ToLower(trigger)) { score += .34; break }
		}
		if strings.Contains(strings.ToLower(joke.Cluster.Name), token) { score += .12 }
	}
	if score == 0 { score = trigramSimilarity(queryLower, textLower) * .35 }
	return math.Min(.98, score)
}

func words(value string) []string {
	fields := strings.FieldsFunc(strings.ToLower(value), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) })
	return fields
}

func trigramSimilarity(left, right string) float64 {
	left = "  " + strings.ToLower(left) + "  "
	right = "  " + strings.ToLower(right) + "  "
	if len(left) < 3 || len(right) < 3 { return 0 }
	grams := make(map[string]int)
	for index := 0; index+3 <= len(left); index++ { grams[left[index:index+3]]++ }
	intersection, total := 0, 0
	for index := 0; index+3 <= len(right); index++ {
		gram := right[index:index+3]
		if grams[gram] > 0 { intersection++; grams[gram]-- }
		total++
	}
	denominator := len(left) - 2 + total
	if denominator == 0 { return 0 }
	return 2 * float64(intersection) / float64(denominator)
}

func (s *Server) semanticSearch(ctx context.Context, query string, excluded map[string]bool, limit int) ([]Joke, error) {
	return s.semanticSearchWithAdult(ctx, query, excluded, limit, false)
}

func (s *Server) semanticSearchWithAdult(ctx context.Context, query string, excluded map[string]bool, limit int, allowAdult bool) ([]Joke, error) {
	vectorContext, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	vector, err := s.ai.Embed(vectorContext, query, true)
	if err != nil { return nil, err }
	if !isUsableEmbedding(vector) { return nil, fmt.Errorf("semantic query embedding is empty or invalid") }

	type result struct { joke Joke; score float64 }
	s.mu.RLock()
	matches := make([]result, 0, len(s.vectors))
	for id, candidateVector := range s.vectors {
		joke, ok := s.jokes[id]
		if !ok || joke.IsDuplicate || (joke.IsAdult && !allowAdult) || excluded[joke.ID] || !isUsableEmbedding(candidateVector) { continue }
		score := dot(vector, candidateVector)
		matches = append(matches, result{joke: joke, score: score})
	}
	s.mu.RUnlock()
	sort.Slice(matches, func(i, j int) bool { return matches[i].score > matches[j].score })
	if len(matches) > limit { matches = matches[:limit] }
	out := make([]Joke, 0, len(matches))
	for _, match := range matches {
		match.joke.Relevance = math.Max(0, math.Min(1, (match.score+1)/2))
		out = append(out, match.joke)
	}
	return out, nil
}

func (s *Server) nearestJokes(vector []float32, limit int, excludeID string) []Joke {
	return s.nearestJokesWithAdult(vector, limit, excludeID, false)
}

func (s *Server) nearestJokesWithAdult(vector []float32, limit int, excludeID string, allowAdult bool) []Joke {
	type result struct { joke Joke; score float64 }
	s.mu.RLock()
	matches := make([]result, 0, len(s.jokes))
	for id, cached := range s.vectors {
		joke := s.jokes[id]
		if joke.ID == excludeID || joke.IsDuplicate || (joke.IsAdult && !allowAdult) { continue }
		matches = append(matches, result{joke: joke, score: dot(vector, cached)})
	}
	s.mu.RUnlock()
	sort.Slice(matches, func(i, j int) bool { return matches[i].score > matches[j].score })
	if len(matches) > limit { matches = matches[:limit] }
	out := make([]Joke, 0, len(matches))
	for _, match := range matches { match.joke.Relevance = math.Max(0, math.Min(1, (match.score+1)/2)); out = append(out, match.joke) }
	return out
}

const (
	nearDuplicateTextThreshold     = .92
	semanticDuplicateTextThreshold = .80
	nearDuplicateCosineThreshold   = .985
)

func (s *Server) isNearDuplicate(text string, vector []float32) bool {
	candidateText := normalizeDuplicateText(text)
	if candidateText == "" {
		return false
	}
	semanticVectorAvailable := isUsableEmbedding(vector)

	s.mu.RLock()
	defer s.mu.RUnlock()
	for id, joke := range s.jokes {
		existingText := normalizeDuplicateText(joke.Text)
		if existingText == "" {
			continue
		}
		if candidateText == existingText {
			return true
		}

		textSimilarity := trigramSimilarity(candidateText, existingText)
		if textSimilarity >= nearDuplicateTextThreshold {
			return true
		}
		// Document vectors also include cluster names and trigger tags. Require
		// strong overlap in the joke text before using their cosine similarity,
		// so shared metadata alone cannot mark unrelated jokes as duplicates.
		if !semanticVectorAvailable || textSimilarity < semanticDuplicateTextThreshold {
			continue
		}
		if cosineSimilarity(vector, s.vectors[id]) >= nearDuplicateCosineThreshold {
			return true
		}
	}
	return false
}

func normalizeDuplicateText(text string) string {
	var normalized strings.Builder
	pendingSpace := false
	for _, char := range strings.ToLower(text) {
		if unicode.IsLetter(char) || unicode.IsNumber(char) {
			if pendingSpace && normalized.Len() > 0 {
				normalized.WriteByte(' ')
			}
			normalized.WriteRune(char)
			pendingSpace = false
		} else {
			pendingSpace = true
		}
	}
	return normalized.String()
}

func cosineSimilarity(left, right []float32) float64 {
	if !isUsableEmbedding(left) || !isUsableEmbedding(right) {
		return 0
	}
	var product, leftNorm, rightNorm float64
	for index := range left {
		leftValue, rightValue := float64(left[index]), float64(right[index])
		product += leftValue * rightValue
		leftNorm += leftValue * leftValue
		rightNorm += rightValue * rightValue
	}
	return product / math.Sqrt(leftNorm*rightNorm)
}
