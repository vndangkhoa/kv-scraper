package api

import (
	"crypto/subtle"
	_ "embed"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"kv-scraper/internal/demo"
	"kv-scraper/internal/engine"
	"kv-scraper/internal/model"
)

//go:embed ui.html
var uiHTML []byte

func RegisterHandlers(mux *http.ServeMux, eng *engine.ScraperEngine, syncMgr *engine.SyncManager, adminToken, selfBaseURL, publicURL string) {
	requireAdmin := func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if adminToken == "" {
				next(w, r)
				return
			}
			tok := extractToken(r)
			if subtle.ConstantTimeCompare([]byte(tok), []byte(adminToken)) != 1 {
				writeJSONError(w, http.StatusUnauthorized, "valid admin token required")
				return
			}
			next(w, r)
		}
	}

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(uiHTML)
	})

	mux.HandleFunc("/api/health", func(w http.ResponseWriter, r *http.Request) {
		sources := eng.Store().List()
		enabledCount := len(eng.Store().Enabled())
		pub := strings.TrimRight(strings.TrimSpace(publicURL), "/")
		if pub == "" && r.Host != "" {
			scheme := "https"
			if r.TLS == nil && !strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
				scheme = "http"
			}
			pub = scheme + "://" + r.Host
		}
		shortHost := strings.TrimPrefix(strings.TrimPrefix(pub, "https://"), "http://")
		writeJSON(w, http.StatusOK, map[string]any{
			"status":         "healthy",
			"service":        "kv-scraper",
			"version":        "1.0.2",
			"totalSources":   len(sources),
			"enabledSources": enabledCount,
			"authRequired":   adminToken != "",
			"publicUrl":      pub,
			"shortHost":      shortHost,
		})
	})

	mux.HandleFunc("/api/sources/health", requireAdmin(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		refresh := r.URL.Query().Get("refresh") == "1" || r.URL.Query().Get("refresh") == "true"
		health := eng.CheckAllHealth(r.Context(), refresh)
		writeJSON(w, http.StatusOK, map[string]any{"health": health})
	}))

	mux.HandleFunc("/manifest.json", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, model.Manifest{
			ID:           "kv-scraper-external",
			Name:         "KV Scraper External Addon",
			Version:      "1.0.2",
			Description:  "Standalone generic REST JSON scraper microservice. User-injected sources are queried per-request while the client handles deduplication and playback.",
			Capabilities: []string{"movie", "catalog", "search"},
			SourceCount:  len(eng.Store().Enabled()),
		})
	})

	// ── Read Endpoints Consumed by Clean KV-Netflix ──

	mux.HandleFunc("/api/catalog", func(w http.ResponseWriter, r *http.Request) {
		category := r.URL.Query().Get("category")
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		if page < 1 {
			page = 1
		}
		movies := eng.FetchCategory(r.Context(), category, page)
		writeJSON(w, http.StatusOK, movies)
	})

	mux.HandleFunc("/api/country", func(w http.ResponseWriter, r *http.Request) {
		country := r.URL.Query().Get("country")
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		if page < 1 {
			page = 1
		}
		movies := eng.FetchCountry(r.Context(), country, page)
		writeJSON(w, http.StatusOK, movies)
	})

	mux.HandleFunc("/api/search", func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query().Get("q")
		if query == "" {
			query = r.URL.Query().Get("keyword")
		}
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		if page < 1 {
			page = 1
		}
		movies := eng.Search(r.Context(), query, page)
		writeJSON(w, http.StatusOK, movies)
	})

	mux.HandleFunc("/api/movie/", func(w http.ResponseWriter, r *http.Request) {
		slug := strings.TrimPrefix(r.URL.Path, "/api/movie/")
		slug = strings.Trim(slug, "/")
		if slug == "" {
			writeJSONError(w, http.StatusBadRequest, "movie slug required")
			return
		}
		details := eng.FetchMovieDetails(r.Context(), slug)
		if len(details) == 0 {
			writeJSONError(w, http.StatusNotFound, "movie not found across enabled sources")
			return
		}
		// Clean KV-Netflix requests ?all=1 so it receives every matched upstream source
		// and performs client-side deduplication + episode server merging itself.
		if r.URL.Query().Get("all") == "1" {
			writeJSON(w, http.StatusOK, details)
			return
		}
		writeJSON(w, http.StatusOK, details[0])
	})

	mux.HandleFunc("/api/genres", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, eng.FetchGenres(r.Context()))
	})

	mux.HandleFunc("/api/countries", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, eng.FetchCountries(r.Context()))
	})

	// ── Admin Endpoints for User-Injected Source Links & Remote Sync ──

	mux.HandleFunc("/api/sync", requireAdmin(func(w http.ResponseWriter, r *http.Request) {
		if syncMgr == nil {
			writeJSONError(w, http.StatusServiceUnavailable, "sync manager not initialized")
			return
		}
		switch r.Method {
		case http.MethodGet:
			writeJSON(w, http.StatusOK, syncMgr.Status())
		case http.MethodPut:
			var req engine.SyncUpdateInput
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				writeJSONError(w, http.StatusBadRequest, "invalid json: "+err.Error())
				return
			}
			st, err := syncMgr.UpdateConfig(req)
			if err != nil {
				writeJSONError(w, http.StatusBadRequest, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, st)
		case http.MethodPost:
			var req struct {
				URL             string `json:"url,omitempty"`
				Token           string `json:"token,omitempty"`
				ClearToken      bool   `json:"clearToken,omitempty"`
				AutoSyncMinutes int    `json:"autoSyncMinutes,omitempty"`
				Mode            string `json:"mode,omitempty"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			if strings.TrimSpace(req.URL) != "" {
				if _, err := syncMgr.UpdateConfig(engine.SyncUpdateInput{
					URL:             req.URL,
					Token:           req.Token,
					ClearToken:      req.ClearToken,
					AutoSyncMinutes: req.AutoSyncMinutes,
					Mode:            req.Mode,
				}); err != nil {
					writeJSONError(w, http.StatusBadRequest, err.Error())
					return
				}
			}
			st, imported, err := syncMgr.FetchAndApply(r.Context(), req.URL, req.Token, req.Mode)
			if err != nil {
				writeJSON(w, http.StatusBadGateway, map[string]any{
					"ok":     false,
					"error":  err.Error(),
					"status": st,
				})
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"ok":       true,
				"imported": imported,
				"status":   st,
			})
		default:
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		}
	}))

	mux.HandleFunc("/api/sources", requireAdmin(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			writeJSON(w, http.StatusOK, map[string]any{"sources": eng.Store().List()})
		case http.MethodPost:
			var cfg model.SourceConfig
			if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
				writeJSONError(w, http.StatusBadRequest, "invalid json: "+err.Error())
				return
			}
			if err := eng.ValidateSource(cfg); err != nil {
				writeJSONError(w, http.StatusBadRequest, err.Error())
				return
			}
			saved, err := eng.Store().Upsert(cfg)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, err.Error())
				return
			}
			eng.InvalidateHealth(saved.ID)
			writeJSON(w, http.StatusCreated, saved)
		default:
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		}
	}))

	mux.HandleFunc("/api/sources/import", requireAdmin(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		var raw json.RawMessage
		if err := json.NewDecoder(r.Body).Decode(&raw); err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid json: "+err.Error())
			return
		}
		var list []model.SourceConfig
		trimmed := strings.TrimSpace(string(raw))
		if strings.HasPrefix(trimmed, "[") {
			if err := json.Unmarshal(raw, &list); err != nil {
				writeJSONError(w, http.StatusBadRequest, "invalid array json: "+err.Error())
				return
			}
		} else {
			var wrapper struct {
				Sources []model.SourceConfig `json:"sources"`
			}
			if err := json.Unmarshal(raw, &wrapper); err == nil && len(wrapper.Sources) > 0 {
				list = wrapper.Sources
			} else {
				var single model.SourceConfig
				if err := json.Unmarshal(raw, &single); err != nil {
					writeJSONError(w, http.StatusBadRequest, "invalid source json: "+err.Error())
					return
				}
				list = []model.SourceConfig{single}
			}
		}

		for _, cfg := range list {
			if err := eng.ValidateSource(cfg); err != nil {
				writeJSONError(w, http.StatusBadRequest, "source "+cfg.Name+": "+err.Error())
				return
			}
		}

		saved, err := eng.Store().Import(list)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		eng.InvalidateAllHealth()
		writeJSON(w, http.StatusOK, map[string]any{"imported": len(saved), "sources": saved})
	}))

	mux.HandleFunc("/api/sources/export", requireAdmin(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"sources": eng.Store().List()})
	}))

	mux.HandleFunc("/api/sources/test", requireAdmin(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		var cfg model.SourceConfig
		if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid json: "+err.Error())
			return
		}
		report := eng.TestSource(r.Context(), cfg)
		status := http.StatusOK
		if !report.OK {
			status = http.StatusBadGateway
		}
		writeJSON(w, status, report)
	}))

	mux.HandleFunc("/api/sources/demo", requireAdmin(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		demos := demo.DemoSourceConfigs(selfBaseURL)
		saved, err := eng.Store().Import(demos)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		eng.InvalidateAllHealth()
		writeJSON(w, http.StatusOK, map[string]any{"imported": len(saved), "sources": saved})
	}))

	mux.HandleFunc("/api/sources/", requireAdmin(func(w http.ResponseWriter, r *http.Request) {
		rawPath := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/sources/"), "/")
		if rawPath == "" {
			writeJSONError(w, http.StatusBadRequest, "source id required")
			return
		}
		if strings.HasSuffix(rawPath, "/health") {
			id := strings.TrimSuffix(rawPath, "/health")
			src, ok := eng.Store().Get(id)
			if !ok {
				writeJSONError(w, http.StatusNotFound, "source not found")
				return
			}
			writeJSON(w, http.StatusOK, eng.CheckSourceHealth(r.Context(), src))
			return
		}
		id := rawPath
		switch r.Method {
		case http.MethodGet:
			src, ok := eng.Store().Get(id)
			if !ok {
				writeJSONError(w, http.StatusNotFound, "source not found")
				return
			}
			writeJSON(w, http.StatusOK, src)
		case http.MethodPut:
			var cfg model.SourceConfig
			if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
				writeJSONError(w, http.StatusBadRequest, "invalid json: "+err.Error())
				return
			}
			cfg.ID = id
			if err := eng.ValidateSource(cfg); err != nil {
				writeJSONError(w, http.StatusBadRequest, err.Error())
				return
			}
			saved, err := eng.Store().Upsert(cfg)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, err.Error())
				return
			}
			eng.InvalidateHealth(id)
			writeJSON(w, http.StatusOK, saved)
		case http.MethodPatch:
			var req struct {
				Enabled bool `json:"enabled"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				writeJSONError(w, http.StatusBadRequest, "invalid json: "+err.Error())
				return
			}
			updated, err := eng.Store().SetEnabled(id, req.Enabled)
			if err != nil {
				writeJSONError(w, http.StatusNotFound, err.Error())
				return
			}
			eng.InvalidateHealth(id)
			writeJSON(w, http.StatusOK, updated)
		case http.MethodDelete:
			if err := eng.Store().Delete(id); err != nil {
				writeJSONError(w, http.StatusNotFound, err.Error())
				return
			}
			eng.InvalidateHealth(id)
			writeJSON(w, http.StatusOK, map[string]string{"deleted": id})
		default:
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		}
	}))
}

func extractToken(r *http.Request) string {
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if strings.HasPrefix(strings.ToLower(auth), "bearer ") {
		return strings.TrimSpace(auth[7:])
	}
	if x := strings.TrimSpace(r.Header.Get("X-Admin-Token")); x != "" {
		return x
	}
	return ""
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func WithCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Accept, Authorization, Content-Type, X-Admin-Token")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
