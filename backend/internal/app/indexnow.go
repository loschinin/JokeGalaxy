package app

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"strings"
	"time"
)

// indexNowEndpoints lists the shared IndexNow API and the Yandex endpoint.
// One notification reaches every participating search engine.
var indexNowEndpoints = []string{
	"https://api.indexnow.org/indexnow",
	"https://yandex.com/indexnow",
}

// notifyIndexNow tells search engines about new or changed public URLs so a
// fresh joke can be indexed within minutes instead of waiting for a recrawl.
// Failures are logged only: indexing must never break publishing.
func (s *Server) notifyIndexNow(paths ...string) {
	key := strings.TrimSpace(s.cfg.IndexNowKey)
	if key == "" || len(paths) == 0 {
		return
	}
	host := strings.TrimPrefix(strings.TrimPrefix(s.cfg.SiteURL, "https://"), "http://")
	if host == "" {
		return
	}
	urls := make([]string, 0, len(paths))
	for _, path := range paths {
		if path == "" {
			continue
		}
		urls = append(urls, s.cfg.SiteURL+path)
	}
	if len(urls) == 0 {
		return
	}
	payload, err := json.Marshal(map[string]any{
		"host": host, "key": key, "keyLocation": s.cfg.SiteURL + "/" + key + ".txt", "urlList": urls,
	})
	if err != nil {
		return
	}
	go func() {
		client := &http.Client{Timeout: 8 * time.Second}
		for _, endpoint := range indexNowEndpoints {
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
			if err != nil {
				cancel()
				continue
			}
			request.Header.Set("Content-Type", "application/json; charset=utf-8")
			response, err := client.Do(request)
			if err == nil {
				_, _ = io.Copy(io.Discard, response.Body)
				response.Body.Close()
			}
			cancel()
			if err != nil {
				log.Printf("IndexNow %s: %v", endpoint, err)
			}
		}
	}()
}
