package ai

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

type testRoundTripper func(*http.Request) (*http.Response, error)

func (roundTrip testRoundTripper) RoundTrip(request *http.Request) (*http.Response, error) {
	return roundTrip(request)
}

func embeddingResponse(request *http.Request, status int, statusText, body string, headers http.Header) *http.Response {
	if headers == nil {
		headers = make(http.Header)
	}
	return &http.Response{
		StatusCode: status,
		Status:     statusText,
		Header:     headers,
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    request,
	}
}

func successfulEmbeddingResponse(request *http.Request) *http.Response {
	values := make([]float32, 256)
	values[0] = 1
	body, _ := json.Marshal(struct {
		Embedding []float32 `json:"embedding"`
	}{Embedding: values})
	return embeddingResponse(request, http.StatusOK, "200 OK", string(body), nil)
}

func newEmbeddingTestClient(transport http.RoundTripper) *Client {
	return &Client{
		HTTP:           &http.Client{Transport: transport},
		YandexAPIKey:   "test-key",
		YandexFolderID: "test-folder",
	}
}

func TestEmbedSpacesConcurrentRequestsBelowYandexQuota(t *testing.T) {
	const requestCount = 3
	starts := make(chan time.Time, requestCount)
	client := newEmbeddingTestClient(testRoundTripper(func(request *http.Request) (*http.Response, error) {
		starts <- time.Now()
		return successfulEmbeddingResponse(request), nil
	}))

	var waitGroup sync.WaitGroup
	requestErrors := make(chan error, requestCount)
	for index := 0; index < requestCount; index++ {
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			if _, err := client.Embed(context.Background(), "test", false); err != nil {
				requestErrors <- err
			}
		}()
	}
	waitGroup.Wait()
	close(requestErrors)
	for err := range requestErrors {
		t.Errorf("Embed() error = %v", err)
	}
	close(starts)

	requestStarts := make([]time.Time, 0, requestCount)
	for start := range starts {
		requestStarts = append(requestStarts, start)
	}
	if len(requestStarts) != requestCount {
		t.Fatalf("request start count = %d, want %d", len(requestStarts), requestCount)
	}
	sort.Slice(requestStarts, func(left, right int) bool { return requestStarts[left].Before(requestStarts[right]) })
	for index := 1; index < len(requestStarts); index++ {
		if got := requestStarts[index].Sub(requestStarts[index-1]); got < embeddingMinInterval-10*time.Millisecond {
			t.Errorf("embedding requests %d and %d were %s apart, want at least %s", index, index+1, got, embeddingMinInterval)
		}
	}
}

func TestEmbedRetriesRateLimitAndHonorsRetryAfter(t *testing.T) {
	calls := 0
	client := newEmbeddingTestClient(testRoundTripper(func(request *http.Request) (*http.Response, error) {
		calls++
		if calls == 1 {
			headers := make(http.Header)
			headers.Set("Retry-After", "1")
			return embeddingResponse(request, http.StatusTooManyRequests, "429 Too Many Requests", `{"error":"rate limit"}`, headers), nil
		}
		return successfulEmbeddingResponse(request), nil
	}))

	started := time.Now()
	vector, err := client.Embed(context.Background(), "test", false)
	if err != nil {
		t.Fatalf("Embed() error = %v", err)
	}
	if calls != 2 {
		t.Fatalf("HTTP request count = %d, want one retry after 429", calls)
	}
	if elapsed := time.Since(started); elapsed < time.Second {
		t.Fatalf("retry completed after %s, want to honor Retry-After: 1", elapsed)
	}
	if len(vector) != 256 {
		t.Fatalf("embedding length = %d, want 256", len(vector))
	}
	if vector[0] != 1 {
		t.Fatalf("first embedding value = %v, want 1", vector[0])
	}
}

func TestEmbeddingRetryDelayUsesExponentialBackoff(t *testing.T) {
	for attempt, want := range []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second} {
		if got := embeddingRetryDelay("", attempt); got != want {
			t.Errorf("embeddingRetryDelay(attempt %d) = %s, want %s", attempt, got, want)
		}
	}
	if got := embeddingRetryDelay("3", 0); got != 3*time.Second {
		t.Errorf("embeddingRetryDelay(Retry-After=3) = %s, want 3s", got)
	}
	if got := embeddingRetryDelay("0", 0); got != 0 {
		t.Errorf("embeddingRetryDelay(Retry-After=0) = %s, want 0s", got)
	}
}

func TestEmbedReturnsTypedErrorAfterRateLimitRetriesAreExhausted(t *testing.T) {
	calls := 0
	client := newEmbeddingTestClient(testRoundTripper(func(request *http.Request) (*http.Response, error) {
		calls++
		headers := make(http.Header)
		headers.Set("Retry-After", "0")
		return embeddingResponse(request, http.StatusTooManyRequests, "429 Too Many Requests", `{"error":"rate limit"}`, headers), nil
	}))

	_, err := client.Embed(context.Background(), "test", false)
	if !errors.Is(err, ErrEmbeddingRateLimited) {
		t.Fatalf("Embed() error = %v, want a typed rate-limit error", err)
	}
	if calls != maxEmbeddingRetries+1 {
		t.Fatalf("HTTP request count = %d, want initial request plus %d retries", calls, maxEmbeddingRetries)
	}
}

func TestCarterMonologueMessagesUseComedyBibleStructure(t *testing.T) {
	story := "На совещании начальник читает правила из таблицы."
	joke := "Подобранная шутка для примера."
	messages := monologueMessages(story, "carter", []string{joke})
	if len(messages) != 2 || messages[0].Role != "system" || messages[1].Role != "user" {
		t.Fatalf("Carter messages = %#v, want system and user messages", messages)
	}

	for _, required := range []string{
		"Установка (серьёзная часть) = Позиция + Тема + Предпосылка",
		"«Странно», «Страшно» или «Сложно»",
		"Позицию «Глупо» не используй",
		"1. Ассоциации по теме (ментальная карта)",
		"Отыгрыш 1 (Реальность)",
		"Микс / Отыгрыш 2 (Вымысел)",
		"4. Сборка (Готовый текст для сцены)",
		"по шести правилам",
	} {
		if !strings.Contains(messages[0].Content, required) {
			t.Errorf("Carter system prompt does not contain %q", required)
		}
	}
	if !strings.Contains(messages[1].Content, story) || !strings.Contains(messages[1].Content, joke) {
		t.Errorf("Carter user prompt should include the story and selected joke: %q", messages[1].Content)
	}
}

func TestOtherMonologueStylesKeepTheirStyleSpecificPrompt(t *testing.T) {
	messages := monologueMessages("Личная история.", "carlin", nil)
	if len(messages) != 2 || !strings.Contains(messages[1].Content, "резкую социальную сатиру") {
		t.Fatalf("Carlin messages = %#v, want the existing Carlin prompt", messages)
	}
	if strings.Contains(messages[0].Content, "Библия комедии") {
		t.Fatal("Carter instructions should not replace the system prompt for other styles")
	}
}
