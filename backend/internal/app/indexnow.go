package app

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// indexNowEndpoints lists the shared IndexNow API and the Yandex endpoint.
// One notification reaches every participating search engine.
var indexNowEndpoints = []string{
	"https://api.indexnow.org/indexnow",
	"https://yandex.com/indexnow",
}

// indexNowPayload builds the IndexNow request body. It returns nil when the
// feature is not configured, so callers can skip network work entirely.
func (s *Server) indexNowPayload(paths []string) []byte {
	key := strings.TrimSpace(s.cfg.IndexNowKey)
	if key == "" || len(paths) == 0 {
		return nil
	}
	host := strings.TrimPrefix(strings.TrimPrefix(s.cfg.SiteURL, "https://"), "http://")
	if host == "" {
		return nil
	}
	urls := make([]string, 0, len(paths))
	for _, path := range paths {
		if path == "" {
			continue
		}
		urls = append(urls, s.cfg.SiteURL+path)
	}
	if len(urls) == 0 {
		return nil
	}
	payload, err := json.Marshal(map[string]any{
		"host": host, "key": key, "keyLocation": s.cfg.SiteURL + "/" + key + ".txt", "urlList": urls,
	})
	if err != nil {
		return nil
	}
	return payload
}

// sendIndexNow submits URLs and reports one short status line per endpoint.
func (s *Server) sendIndexNow(paths []string) []string {
	payload := s.indexNowPayload(paths)
	if payload == nil {
		return nil
	}
	client := &http.Client{Timeout: 10 * time.Second}
	results := make([]string, 0, len(indexNowEndpoints))
	for _, endpoint := range indexNowEndpoints {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
		if err != nil {
			cancel()
			results = append(results, endpointName(endpoint)+": ошибка запроса")
			continue
		}
		request.Header.Set("Content-Type", "application/json; charset=utf-8")
		response, err := client.Do(request)
		if err != nil {
			cancel()
			log.Printf("IndexNow %s: %v", endpoint, err)
			results = append(results, endpointName(endpoint)+": нет ответа")
			continue
		}
		_, _ = io.Copy(io.Discard, response.Body)
		response.Body.Close()
		cancel()
		results = append(results, endpointName(endpoint)+": "+response.Status)
	}
	return results
}

func endpointName(endpoint string) string {
	parsed, err := url.Parse(endpoint)
	if err != nil || parsed.Host == "" {
		return endpoint
	}
	return parsed.Host
}

// notifyIndexNow tells search engines about new or changed public URLs so a
// fresh joke can be indexed within minutes instead of waiting for a recrawl.
// It runs in the background: indexing must never slow down or break publishing.
func (s *Server) notifyIndexNow(paths ...string) {
	if s.indexNowPayload(paths) == nil {
		return
	}
	go s.sendIndexNow(paths)
}

// sitemapSeedPaths lists stable pages worth re-submitting by hand, e.g. after
// the first deploy or a large content change.
func (s *Server) sitemapSeedPaths() []string {
	paths := []string{"/", "/jokes", "/rules", "/payments", "/offer", "/requisites"}
	for _, cluster := range s.clusterList() {
		paths = append(paths, "/cluster/"+url.PathEscape(cluster.Slug))
	}
	return paths
}
