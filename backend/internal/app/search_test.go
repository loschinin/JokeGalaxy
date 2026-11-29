package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type searchTestRoundTripper func(*http.Request) (*http.Response, error)

func (roundTrip searchTestRoundTripper) RoundTrip(request *http.Request) (*http.Response, error) {
	return roundTrip(request)
}

func newSearchTestServer(t *testing.T) *Server {
	t.Helper()
	server, err := New(Config{})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	t.Cleanup(server.Close)
	return server
}

func saunaJoke() Joke {
	joke := Joke{
		ID:               "1364",
		Text:             "Полина пошла с тремя мужиками в баню и вообще не парилась.",
		Triggers:         []string{"париться", "баня", "парилка"},
		Cluster:          Cluster{ID: 1, Name: "Каламбуры и игра слов", Slug: "puns"},
		Author:           Author{ID: "1", Username: "Автор"},
		EmbeddingVersion: embeddingTextVersion,
	}
	joke.Embedding = embeddingBytes(hashEmbedding(embeddingText(joke.Text, joke.Triggers, joke.Cluster)))
	return joke
}

func successfulEmbeddingTransport(t *testing.T, captureText ...func(string)) searchTestRoundTripper {
	t.Helper()
	return func(request *http.Request) (*http.Response, error) {
		var payload struct {
			ModelURI string `json:"modelUri"`
			Text     string `json:"text"`
		}
		if err := json.NewDecoder(request.Body).Decode(&payload); err != nil {
			return nil, err
		}
		if len(captureText) > 0 && captureText[0] != nil {
			captureText[0](payload.Text)
		}
		if !strings.Contains(payload.ModelURI, "text-search-") {
			t.Fatalf("unexpected embedding model URI %q", payload.ModelURI)
		}
		values := make([]float32, embeddingDimensions)
		values[0] = 1
		body, err := json.Marshal(struct {
			Embedding []float32 `json:"embedding"`
		}{Embedding: values})
		if err != nil {
			return nil, err
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(bytes.NewReader(body)),
			Request:    request,
		}, nil
	}
}

func configureSearchEmbeddings(server *Server, transport http.RoundTripper) {
	server.ai.YandexAPIKey = "test-key"
	server.ai.YandexFolderID = "test-folder"
	server.ai.HTTP = &http.Client{Transport: transport}
}

func TestSemanticEmbeddingBytesRejectsUnavailableOrInvalidVectors(t *testing.T) {
	values := hashEmbedding("fallback-only")
	if embedding := semanticEmbeddingBytes(values, errors.New("Yandex unavailable")); embedding != nil {
		t.Fatal("semanticEmbeddingBytes() persisted a fallback vector")
	}
	if embedding := semanticEmbeddingBytes(make([]float32, embeddingDimensions), nil); embedding != nil {
		t.Fatal("semanticEmbeddingBytes() persisted a zero vector")
	}
	values[0] = 1
	if embedding := semanticEmbeddingBytes(values, nil); len(embedding) != embeddingDimensions*4 {
		t.Fatalf("valid embedding length = %d, want %d", len(embedding), embeddingDimensions*4)
	}
}

func TestStoredSemanticVectorRejectsLegacyHashEmbedding(t *testing.T) {
	joke := saunaJoke()
	if _, ok := storedSemanticVector(joke); ok {
		t.Fatal("legacy hash embedding was accepted as a semantic vector")
	}
}

func TestStoredSemanticVectorRejectsOldEmbeddingVersion(t *testing.T) {
	joke := saunaJoke()
	oldVector := make([]float32, embeddingDimensions)
	oldVector[0] = 1
	joke.Embedding = embeddingBytes(oldVector)
	joke.EmbeddingVersion = embeddingTextVersion - 1
	if _, ok := storedSemanticVector(joke); ok {
		t.Fatal("embedding from an older text format was accepted as current")
	}
}

func TestNearDuplicateFlagsNormalizedTextWithoutSemanticEmbedding(t *testing.T) {
	server := newSearchTestServer(t)
	server.cacheJoke(Joke{ID: "1", Text: "Вчера я спросил у врача: почему болит голова?"})

	if !server.isNearDuplicate("ВЧЕРА я спросил у врача — почему болит голова!!!", nil) {
		t.Fatal("normalized exact-text duplicate was missed without an embedding")
	}
	if server.isNearDuplicate("В магазине закончился хлеб, и покупатель ушёл домой.", nil) {
		t.Fatal("unrelated joke was marked as duplicate without an embedding")
	}
}

func TestNearDuplicateFlagsStrongTextMatchWithoutSemanticEmbedding(t *testing.T) {
	server := newSearchTestServer(t)
	existing := "Папа спросил сына, почему он получил двойку по математике. Сын ответил, что учитель сказал: я не знаю деление."
	candidate := "Папа спросил сына, почему он получил двойку по математике. Сын ответил, что учитель сказал: я не понимаю деление."
	if similarity := trigramSimilarity(normalizeDuplicateText(candidate), normalizeDuplicateText(existing)); similarity < nearDuplicateTextThreshold {
		t.Fatalf("test text similarity = %.3f, want at least %.2f", similarity, nearDuplicateTextThreshold)
	}
	server.cacheJoke(Joke{ID: "1", Text: existing})

	if !server.isNearDuplicate(candidate, nil) {
		t.Fatal("strong textual near-duplicate was missed without a semantic embedding")
	}
}

func TestNearDuplicateRequiresTextEvidenceForCosineMatch(t *testing.T) {
	server := newSearchTestServer(t)
	vector := make([]float32, embeddingDimensions)
	vector[0] = 1
	server.cacheJoke(Joke{
		ID:               "1",
		Text:             "Врач спросил пациента, почему тот пришёл без зонта в дождь.",
		Embedding:        embeddingBytes(vector),
		EmbeddingVersion: embeddingTextVersion,
	})

	unrelated := "В магазине закончился хлеб, и покупатель решил приготовить дома пирог."
	if server.isNearDuplicate(unrelated, vector) {
		t.Fatal("high cosine similarity alone marked an unrelated joke as duplicate")
	}
	if server.isNearDuplicate(unrelated, hashEmbedding(unrelated)) {
		t.Fatal("fallback hash vector was treated as semantic duplicate evidence")
	}
}

func TestNearDuplicateUsesSemanticSimilarityOnlyWithStrongTextOverlap(t *testing.T) {
	server := newSearchTestServer(t)
	vector := make([]float32, embeddingDimensions)
	vector[0] = 1
	existing := "Вчера я спросил у врача: доктор, почему у меня болит голова? Он ответил: потому что она у тебя есть."
	candidate := "Как-то спросил у врача, почему у меня болит голова. Он ответил: потому что она у тебя есть."
	server.cacheJoke(Joke{
		ID:               "1",
		Text:             existing,
		Embedding:        embeddingBytes(vector),
		EmbeddingVersion: embeddingTextVersion,
	})

	textSimilarity := trigramSimilarity(normalizeDuplicateText(candidate), normalizeDuplicateText(existing))
	if textSimilarity < semanticDuplicateTextThreshold || textSimilarity >= nearDuplicateTextThreshold {
		t.Fatalf("test text similarity = %.3f, want between %.2f and %.2f", textSimilarity, semanticDuplicateTextThreshold, nearDuplicateTextThreshold)
	}
	if server.isNearDuplicate(candidate, nil) {
		t.Fatal("medium text overlap was marked as duplicate without semantic evidence")
	}
	if !server.isNearDuplicate(candidate, vector) {
		t.Fatal("semantically matching joke with strong text overlap was not marked as duplicate")
	}
}

func TestEmbeddingTextIncludesClusterNameAndSlug(t *testing.T) {
	cluster := Cluster{Name: "IT и программисты", Slug: "it"}
	document := embeddingText("Шутка о коде", []string{"код"}, cluster)
	for _, part := range []string{"Кластер: IT и программисты", "(it)", "Темы: код", "Шутка о коде"} {
		if !strings.Contains(document, part) {
			t.Errorf("embedding text %q does not contain cluster-aware part %q", document, part)
		}
	}
	other := embeddingText("Шутка о коде", []string{"код"}, Cluster{Name: "Каламбуры и игра слов", Slug: "puns"})
	if document == other {
		t.Fatal("embedding text did not change when the cluster changed")
	}
}

func TestSemanticModeFallsBackToTagsWhenQueryEmbeddingIsUnavailable(t *testing.T) {
	server := newSearchTestServer(t)
	joke := saunaJoke()
	server.cacheJoke(joke)

	if _, err := server.semanticSearch(context.Background(), "баня", nil, 24); err == nil {
		t.Fatal("semanticSearch() error = nil without an embeddings client configuration")
	}
	if server.hasSemanticVector(1364) {
		t.Fatal("fallback hash vector should not be used for semantic ranking")
	}

	response := server.search(context.Background(), "баня", "semantic")
	if !response.SemanticFallback {
		t.Fatal("SemanticFallback = false, want true when query embedding is unavailable")
	}
	if len(response.SemanticResults) == 0 || response.SemanticResults[0].ID != "1364" {
		t.Fatalf("semantic fallback results = %#v, want sauna joke 1364", response.SemanticResults)
	}
}

func TestSemanticModeIncludesLexicalMatchForMissingDocumentVector(t *testing.T) {
	server := newSearchTestServer(t)
	configureSearchEmbeddings(server, successfulEmbeddingTransport(t))
	server.reindexMu.Lock()
	server.reindexClosed = true // Keep this search test independent of the background repair worker.
	server.reindexMu.Unlock()

	server.cacheJoke(saunaJoke())
	response := server.search(context.Background(), "баня", "semantic")
	if !response.SemanticFallback {
		t.Fatal("SemanticFallback = false, want true when a document vector is missing")
	}
	if len(response.SemanticResults) == 0 || response.SemanticResults[0].ID != "1364" {
		t.Fatalf("semantic results = %#v, want sauna joke 1364", response.SemanticResults)
	}
}

func TestSemanticModePrioritizesDirectTriggerMatchAlongsideVectors(t *testing.T) {
	server := newSearchTestServer(t)
	configureSearchEmbeddings(server, successfulEmbeddingTransport(t))

	joke := saunaJoke()
	values := make([]float32, embeddingDimensions)
	values[1] = 1 // Orthogonal to the fake query embedding.
	joke.Embedding = embeddingBytes(values)
	server.cacheJoke(joke)

	response := server.search(context.Background(), "баня", "semantic")
	if response.SemanticFallback {
		t.Fatal("SemanticFallback = true, want normal vector search")
	}
	if len(response.SemanticResults) == 0 || response.SemanticResults[0].ID != "1364" {
		t.Fatalf("semantic results = %#v, want direct trigger match 1364 first", response.SemanticResults)
	}
	if response.SemanticResults[0].Relevance < .98 {
		t.Fatalf("direct trigger relevance = %v, want at least 0.98", response.SemanticResults[0].Relevance)
	}
}

func TestDuplicateWithoutEmbeddingStillNeedsMapBackfill(t *testing.T) {
	server := newSearchTestServer(t)
	server.cacheJoke(Joke{ID: "99", Text: "Копия", IsDuplicate: true})
	if !server.hasMissingSemanticVectors() {
		t.Fatal("missing embedding for a map-visible duplicate was ignored")
	}
	if joke, ok := server.nextJokeNeedingEmbedding(nil); !ok || joke.ID != "99" {
		t.Fatalf("next joke needing embedding = (%q, %t), want duplicate 99", joke.ID, ok)
	}
}

func TestBackfillRecomputesPCAAfterAllStaleVectorsAreReindexed(t *testing.T) {
	server := newSearchTestServer(t)
	requestCount := 0
	transport := searchTestRoundTripper(func(request *http.Request) (*http.Response, error) {
		requestCount++
		values := make([]float32, embeddingDimensions)
		if requestCount <= 2 {
			values[0] = 1
		} else {
			values[1] = 1
		}
		body, err := json.Marshal(struct {
			Embedding []float32 `json:"embedding"`
		}{Embedding: values})
		if err != nil {
			return nil, err
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(bytes.NewReader(body)),
			Request:    request,
		}, nil
	})
	configureSearchEmbeddings(server, transport)
	for _, id := range []string{"1", "2", "3"} {
		server.cacheJoke(Joke{
			ID:               id,
			Text:             "Старая шутка " + id,
			Cluster:          Cluster{ID: 1, Name: "Каламбуры и игра слов", Slug: "puns"},
			EmbeddingVersion: embeddingTextVersion - 1,
			IsDuplicate:      id == "2",
		})
	}

	server.reindexMissingEmbeddings()

	server.mu.RLock()
	initialized := server.pcaInitialized
	positions := [][3]float64{server.coordinates[1], server.coordinates[2], server.coordinates[3]}
	server.mu.RUnlock()
	if requestCount != 3 {
		t.Fatalf("embedding request count = %d, want 3 stale records reindexed", requestCount)
	}
	if !initialized {
		t.Fatal("PCA basis was not recomputed after the backfill introduced nondegenerate vectors")
	}
	if positions[0] != positions[1] || positions[0] == positions[2] {
		t.Fatalf("recomputed positions = %v, want identical vectors together and the different vector apart", positions)
	}
}

func TestBackfillRetriesTransientEmbeddingRateLimit(t *testing.T) {
	server := newSearchTestServer(t)
	requestCount := 0
	successTransport := successfulEmbeddingTransport(t)
	transport := searchTestRoundTripper(func(request *http.Request) (*http.Response, error) {
		requestCount++
		if requestCount == 1 {
			headers := make(http.Header)
			headers.Set("Retry-After", "0")
			return &http.Response{
				StatusCode: http.StatusTooManyRequests,
				Status:     "429 Too Many Requests",
				Header:     headers,
				Body:       io.NopCloser(strings.NewReader(`{"error":"rate limit"}`)),
				Request:    request,
			}, nil
		}
		return successTransport(request)
	})
	configureSearchEmbeddings(server, transport)
	server.cacheJoke(saunaJoke())

	server.reindexMissingEmbeddings()

	if requestCount != 2 {
		t.Fatalf("embedding request count = %d, want one retry after 429", requestCount)
	}
	if !server.hasSemanticVector(1364) {
		t.Fatal("backfill stopped after a transient 429 instead of embedding the joke")
	}
}

func TestMissingLegacyEmbeddingIsBackfilled(t *testing.T) {
	server := newSearchTestServer(t)
	var embeddedDocument string
	configureSearchEmbeddings(server, successfulEmbeddingTransport(t, func(text string) { embeddedDocument = text }))
	server.cacheJoke(saunaJoke())

	server.reindexMissingEmbeddings()

	if !strings.Contains(embeddedDocument, "Кластер: Каламбуры и игра слов") {
		t.Fatalf("backfill embedding document = %q, want the joke's cluster included", embeddedDocument)
	}
	if !server.hasSemanticVector(1364) {
		t.Fatal("backfilled joke still has no usable semantic vector")
	}
	joke, ok := server.getJoke(context.Background(), 1364)
	if !ok {
		t.Fatal("backfilled joke disappeared from the cache")
	}
	if len(joke.Embedding) != embeddingDimensions*4 || isLegacyHashEmbedding(joke) {
		t.Fatal("backfilled joke does not contain a real document embedding")
	}
	if joke.EmbeddingVersion != embeddingTextVersion {
		t.Fatalf("backfilled embedding version = %d, want %d", joke.EmbeddingVersion, embeddingTextVersion)
	}
	if server.hasMissingSemanticVectors() {
		t.Fatal("missing semantic vectors remain after backfilling the only joke")
	}
}
