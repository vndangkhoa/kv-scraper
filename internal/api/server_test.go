package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"kv-scraper/internal/demo"
	"kv-scraper/internal/engine"
	"kv-scraper/internal/model"
)

func TestAPI_AdminAuthDemoAndMultiDetail(t *testing.T) {
	store, err := engine.NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}

	var eng *engine.ScraperEngine
	mux := http.NewServeMux()
	demo.RegisterDemoRoutes(mux)

	ts := httptest.NewServer(WithCORS(mux))
	defer ts.Close()

	eng = engine.NewScraperEngine(store, true, ts.URL)
	RegisterHandlers(mux, eng, "secret-token", ts.URL)

	// Unauthenticated POST to /api/sources/demo must be rejected.
	resp, err := http.Post(ts.URL+"/api/sources/demo", "application/json", nil)
	if err != nil {
		t.Fatalf("post demo unauth: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", resp.StatusCode)
	}

	// Authenticated POST loads both legal demo mirrors.
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/sources/demo", nil)
	req.Header.Set("Authorization", "Bearer secret-token")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("post demo auth: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 with token, got %d", resp.StatusCode)
	}

	// /api/catalog returns items from both mirrors (Mirror A has 3, Mirror B has 2 -> 5 raw entries for client dedup).
	catResp, err := http.Get(ts.URL + "/api/catalog?category=home&page=1")
	if err != nil {
		t.Fatalf("get catalog: %v", err)
	}
	defer catResp.Body.Close()
	var items []model.RophimMovie
	if err := json.NewDecoder(catResp.Body).Decode(&items); err != nil {
		t.Fatalf("decode catalog: %v", err)
	}
	if len(items) != 5 {
		t.Fatalf("expected 5 raw items from 2 demo mirrors, got %d", len(items))
	}

	// /api/movie/big-buck-bunny?all=1 matches Mirror A by slug AND Mirror B by TMDB/title fallback!
	detResp, err := http.Get(ts.URL + "/api/movie/big-buck-bunny?all=1")
	if err != nil {
		t.Fatalf("get movie: %v", err)
	}
	defer detResp.Body.Close()
	var details []model.RophimMovie
	if err := json.NewDecoder(detResp.Body).Decode(&details); err != nil {
		t.Fatalf("decode details: %v", err)
	}
	if len(details) != 2 {
		t.Fatalf("expected 2 detail records from Mirror A + Mirror B, got %d", len(details))
	}

	// Empty /api/sources/import validation check.
	badReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/sources", bytes.NewBufferString(`{"name":"","baseUrl":""}`))
	badReq.Header.Set("X-Admin-Token", "secret-token")
	badResp, err := http.DefaultClient.Do(badReq)
	if err != nil {
		t.Fatalf("bad post: %v", err)
	}
	_ = badResp.Body.Close()
	if badResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 on invalid source config, got %d", badResp.StatusCode)
	}
}
