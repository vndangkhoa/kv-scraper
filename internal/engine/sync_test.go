package engine

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"kv-scraper/internal/model"
)

func TestNormalizeRemoteSourcesURL(t *testing.T) {
	p, api, gh, err := NormalizeRemoteSourcesURL("https://git.example.org/alice/kv-scraper-sources")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if gh {
		t.Fatal("expected non-github host")
	}
	if p != "https://git.example.org/alice/kv-scraper-sources/raw/branch/main/sources.json" {
		t.Fatalf("unexpected primaryUrl: %s", p)
	}
	if api != "https://git.example.org/api/v1/repos/alice/kv-scraper-sources/raw/sources.json?ref=main" {
		t.Fatalf("unexpected forgejoAPIURL: %s", api)
	}

	p2, _, gh2, err := NormalizeRemoteSourcesURL("gh:alice/my-sources@dev")
	if err != nil {
		t.Fatalf("unexpected gh err: %v", err)
	}
	if !gh2 || p2 != "https://raw.githubusercontent.com/alice/my-sources/dev/sources.json" {
		t.Fatalf("unexpected gh expansion: %s (gh=%v)", p2, gh2)
	}

	p3, api3, gh3, err := NormalizeRemoteSourcesURLWithDefault("alice/kv-scraper-sources", "git.example.org")
	if err != nil {
		t.Fatalf("unexpected bare owner/repo err: %v", err)
	}
	if gh3 || p3 != "https://git.example.org/alice/kv-scraper-sources/raw/branch/main/sources.json" ||
		api3 != "https://git.example.org/api/v1/repos/alice/kv-scraper-sources/raw/sources.json?ref=main" {
		t.Fatalf("unexpected bare owner/repo expansion: p3=%s api3=%s gh3=%v", p3, api3, gh3)
	}

	p4, api4, gh4, err := NormalizeRemoteSourcesURLWithDefault("fj:alice/kv-scraper-sources@dev", "git.example.org")
	if err != nil || gh4 || p4 != "https://git.example.org/alice/kv-scraper-sources/raw/branch/dev/sources.json" ||
		api4 != "https://git.example.org/api/v1/repos/alice/kv-scraper-sources/raw/sources.json?ref=dev" {
		t.Fatalf("unexpected fj shorthand: p4=%s api4=%s gh4=%v err=%v", p4, api4, gh4, err)
	}
}

func TestSyncManager_ForgejoFallbackAndEmptySafetyGuard(t *testing.T) {
	var gotAuth string
	remoteSources := `[]`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		switch r.URL.Path {
		case "/alice/kv-scraper-sources/raw/branch/main/sources.json":
			// Simulate Forgejo web UI returning 404/login HTML on raw URL for private repo
			http.Error(w, "login required", http.StatusNotFound)
		case "/api/v1/repos/alice/kv-scraper-sources/raw/sources.json":
			if gotAuth != "token fg-secret-123" {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(remoteSources))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	// Seed one existing local source to ensure empty [] remote file doesn't wipe it.
	_, err = store.Upsert(model.SourceConfig{
		ID:      "existing-1",
		Name:    "Existing Source",
		Enabled: true,
		BaseURL: "https://media.example.org",
	})
	if err != nil {
		t.Fatalf("seed Upsert: %v", err)
	}

	eng := NewScraperEngine(store, true, "")
	syncMgr, err := NewSyncManager(t.TempDir(), eng, true)
	if err != nil {
		t.Fatalf("NewSyncManager: %v", err)
	}

	_, err = syncMgr.UpdateConfig(SyncUpdateInput{
		URL:   srv.URL + "/alice/kv-scraper-sources",
		Token: "fg-secret-123",
		Mode:  "replace",
	})
	if err != nil {
		t.Fatalf("UpdateConfig: %v", err)
	}

	// 1. Empty [] remote file succeeds via API fallback and does NOT wipe existing-1.
	st, cnt, err := syncMgr.FetchAndApply(context.Background(), "", "", "")
	if err != nil {
		t.Fatalf("FetchAndApply empty: %v", err)
	}
	if cnt != 0 || st.LastSyncError != "" || !st.HasToken {
		t.Fatalf("unexpected sync status on empty remote: cnt=%d st=%+v", cnt, st)
	}
	if len(store.List()) != 1 {
		t.Fatalf("expected existing local source preserved on empty [], got %d", len(store.List()))
	}

	// 2. Non-empty remote file replaces sources cleanly.
	payload, _ := json.Marshal([]model.SourceConfig{
		{
			ID:      "remote-a",
			Name:    "Remote A",
			Enabled: true,
			BaseURL: "https://api-a.example.org",
			Endpoints: model.EndpointTemplates{
				HomeURL: "{baseUrl}/list?page={page}",
			},
		},
		{
			ID:      "remote-b",
			Name:    "Remote B",
			Enabled: true,
			BaseURL: "https://api-b.example.org",
		},
	})
	remoteSources = string(payload)

	st, cnt, err = syncMgr.FetchAndApply(context.Background(), "", "", "")
	if err != nil {
		t.Fatalf("FetchAndApply non-empty: %v", err)
	}
	if cnt != 2 || len(store.List()) != 2 {
		t.Fatalf("expected 2 synced sources replacing local store, got cnt=%d len=%d", cnt, len(store.List()))
	}
}
