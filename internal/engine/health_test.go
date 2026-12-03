package engine

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"kv-scraper/internal/model"
)

func TestCheckAllHealth_CategorizesHealthyEmptyErrorAndDisabled(t *testing.T) {
	healthySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"items": []map[string]any{
				{"id": "m1", "name": "Open Movie", "slug": "open-movie"},
				{"id": "m2", "name": "Second Movie", "slug": "second-movie"},
			},
		})
	}))
	defer healthySrv.Close()

	emptySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"items":[]}`))
	}))
	defer emptySrv.Close()

	badSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<html>not json</html>"))
	}))
	defer badSrv.Close()

	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	_, err = store.Import([]model.SourceConfig{
		{
			ID:        "src-healthy",
			Name:      "Healthy Feed",
			Enabled:   true,
			BaseURL:   healthySrv.URL,
			Endpoints: model.EndpointTemplates{HomeURL: "{baseUrl}/list?page={page}"},
		},
		{
			ID:        "src-empty",
			Name:      "Empty Feed",
			Enabled:   true,
			BaseURL:   emptySrv.URL,
			Endpoints: model.EndpointTemplates{HomeURL: "{baseUrl}/list?page={page}"},
		},
		{
			ID:        "src-html",
			Name:      "HTML Error Feed",
			Enabled:   true,
			BaseURL:   badSrv.URL,
			Endpoints: model.EndpointTemplates{HomeURL: "{baseUrl}/list?page={page}"},
		},
		{
			ID:        "src-off",
			Name:      "Disabled Feed",
			Enabled:   false,
			BaseURL:   healthySrv.URL,
			Endpoints: model.EndpointTemplates{HomeURL: "{baseUrl}/list?page={page}"},
		},
	})
	if err != nil {
		t.Fatalf("Import: %v", err)
	}

	eng := NewScraperEngine(store, true, "")
	results := eng.CheckAllHealth(context.Background(), true)
	if len(results) != 4 {
		t.Fatalf("expected 4 health entries, got %d", len(results))
	}

	if results[0].Status != "healthy" || results[0].ItemCount != 2 {
		t.Fatalf("expected src-healthy healthy with 2 items, got %+v", results[0])
	}
	if results[1].Status != "empty" || results[1].ItemCount != 0 {
		t.Fatalf("expected src-empty empty, got %+v", results[1])
	}
	if results[2].Status != "error" || results[2].Error == "" {
		t.Fatalf("expected src-html error, got %+v", results[2])
	}
	if results[3].Status != "disabled" {
		t.Fatalf("expected src-off disabled, got %+v", results[3])
	}
}
