package app

import "net/http"

// handleAdminSEO reports indexing configuration and lets an administrator
// re-submit key URLs to IndexNow without shell access to the server.
func (s *Server) handleAdminSEO(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAdmin(w, r); !ok { return }
	jokes, users := s.sitemapCounts(r)
	seller := currentSeller()
	writeJSON(w, http.StatusOK, map[string]any{
		"index_now_enabled":    s.cfg.IndexNowKey != "",
		"yandex_verified":      s.cfg.YandexVerification != "",
		"google_verified":      s.cfg.GoogleVerification != "",
		"site_url":             s.cfg.SiteURL,
		"sitemap_url":          s.cfg.SiteURL + "/sitemap.xml",
		"public_jokes":         jokes,
		"users":                users,
		"tags":                 len(s.popularTagList(1000000)),
		"key_file":             s.cfg.SiteURL + "/" + s.cfg.IndexNowKey + ".txt",
		"seed_paths":           s.sitemapSeedPaths(),
		// The seller documents need public data before search engines index them.
		"seller_configured": seller.Name != "" && seller.INN != "" && seller.Email != "",
	})
}

// handleAdminPingIndexNow re-submits the seed pages (home, list, rules,
// payments, offer, requisites and every cluster) and reports endpoint status.
func (s *Server) handleAdminPingIndexNow(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAdmin(w, r); !ok { return }
	if s.cfg.IndexNowKey == "" {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "INDEXNOW_KEY не настроен на сервере."})
		return
	}
	results := s.sendIndexNow(s.sitemapSeedPaths())
	writeJSON(w, http.StatusOK, map[string]any{"results": results, "count": len(s.sitemapSeedPaths())})
}
