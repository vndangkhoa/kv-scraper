package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"kv-scraper/internal/demo"
	"kv-scraper/internal/engine"
	"kv-scraper/internal/model"
)

func TestAPI_AdminAuthDemoAndMultiDetail(t *testing.T) {
	dir := t.TempDir()
	store, err := engine.NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}

	var eng *engine.ScraperEngine
	mux := http.NewServeMux()
	demo.RegisterDemoRoutes(mux)

	ts := httptest.NewServer(WithCORS(mux))
	defer ts.Close()

	eng = engine.NewScraperEngine(store, true, ts.URL)
	syncMgr, err := engine.NewSyncManager(dir, eng, true)
	if err != nil {
		t.Fatalf("NewSyncManager: %v", err)
	}
	RegisterHandlers(mux, eng, syncMgr, "secret-token", ts.URL, "https://s.example.org")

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

	// Verify /api/sync redacts saved private repo token cleanly.
	_, err = syncMgr.UpdateConfig(engine.SyncUpdateInput{
		URL:   "https://git.example.org/alice/kv-scraper-sources",
		Token: "super-private-token",
	})
	if err != nil {
		t.Fatalf("UpdateConfig: %v", err)
	}
	syncReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/sync", nil)
	syncReq.Header.Set("Authorization", "Bearer secret-token")
	syncResp, err := http.DefaultClient.Do(syncReq)
	if err != nil {
		t.Fatalf("get sync: %v", err)
	}
	defer syncResp.Body.Close()
	if syncResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on GET /api/sync, got %d", syncResp.StatusCode)
	}
	var rawBuf bytes.Buffer
	_, _ = rawBuf.ReadFrom(syncResp.Body)
	if strings.Contains(rawBuf.String(), "super-private-token") || !strings.Contains(rawBuf.String(), `"hasToken":true`) {
		t.Fatalf("expected redacted sync status with hasToken:true, got %s", rawBuf.String())
	}

	// Verify /api/health returns shortHost & publicUrl cleanly.
	hResp, err := http.Get(ts.URL + "/api/health")
	if err != nil {
		t.Fatalf("get health: %v", err)
	}
	defer hResp.Body.Close()
	var hMap map[string]any
	if err := json.NewDecoder(hResp.Body).Decode(&hMap); err != nil {
		t.Fatalf("decode health: %v", err)
	}
	if hMap["shortHost"] != "s.example.org" || hMap["publicUrl"] != "https://s.example.org" {
		t.Fatalf("expected s.example.org in /api/health, got %+v", hMap)
	}

	// Verify /api/sources/health & /api/sources/{id}/health work cleanly.
	shReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/sources/health?refresh=1", nil)
	shReq.Header.Set("Authorization", "Bearer secret-token")
	shResp, err := http.DefaultClient.Do(shReq)
	if err != nil {
		t.Fatalf("get sources health: %v", err)
	}
	defer shResp.Body.Close()
	if shResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on GET /api/sources/health, got %d", shResp.StatusCode)
	}
	var shBody struct {
		Health []model.SourceHealth `json:"health"`
	}
	if err := json.NewDecoder(shResp.Body).Decode(&shBody); err != nil {
		t.Fatalf("decode sources health: %v", err)
	}
	if len(shBody.Health) != 2 || shBody.Health[0].Status != "healthy" {
		t.Fatalf("expected 2 healthy demo sources, got %+v", shBody.Health)
	}
}

func TestAPI_OpenModeWithoutAdminToken(t *testing.T) {
	dir := t.TempDir()
	store, err := engine.NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	mux := http.NewServeMux()
	ts := httptest.NewServer(WithCORS(mux))
	defer ts.Close()

	eng := engine.NewScraperEngine(store, true, ts.URL)
	syncMgr, _ := engine.NewSyncManager(dir, eng, true)
	RegisterHandlers(mux, eng, syncMgr, "", ts.URL, "")

	resp, err := http.Get(ts.URL + "/api/sources/health")
	if err != nil {
		t.Fatalf("get open sources health: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 without token in open mode, got %d", resp.StatusCode)
	}
}
