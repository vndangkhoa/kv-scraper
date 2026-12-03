package engine

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"kv-scraper/internal/model"
)

func TestScraperEngine_NestedListFailoverAndCrossSourceDedup(t *testing.T) {
	// Source A returns nested data.items envelope with relative image path + grouped episodes.
	srvA := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/list":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": map[string]any{
					"APP_DOMAIN_CDN_IMAGE": "https://cdn-a.example.org",
					"items": []map[string]any{
						{
							"_id":         "a-1",
							"name":        "Hành Tinh Cát: Phần 2",
							"origin_name": "Dune: Part Two",
							"slug":        "hanh-tinh-cat-2",
							"poster_url":  "/img/dune2.jpg",
							"year":        2024,
							"tmdb":        map[string]any{"id": 693134},
						},
					},
				},
			})
		case r.URL.Path == "/movie/hanh-tinh-cat-2":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": map[string]any{
					"APP_DOMAIN_CDN_IMAGE": "https://cdn-a.example.org",
					"item": map[string]any{
						"_id":         "a-1",
						"name":        "Hành Tinh Cát: Phần 2",
						"origin_name": "Dune: Part Two",
						"slug":        "hanh-tinh-cat-2",
						"poster_url":  "/img/dune2.jpg",
						"content":     "<p>Epic &amp; sci-fi sequel</p>",
						"year":        2024,
						"tmdb":        map[string]any{"id": 693134},
						"episodes": []map[string]any{
							{
								"server_name": "VIP #1",
								"server_data": []map[string]any{
									{"name": "Full", "link_m3u8": "https://stream-a.example.org/dune2.m3u8"},
								},
							},
						},
					},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srvA.Close()

	// Dead primary + healthy mirror for Source B, using a different slug but matching TMDB ID/OriginalTitle.
	srvB := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/search":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"items": []map[string]any{
					{
						"id":             "b-99",
						"title":          "Dune Part 2",
						"original_title": "Dune: Part Two",
						"slug":           "dune-part-two-alt",
						"poster":         "https://cdn-b.example.org/dune2.jpg",
						"year":           2024,
						"tmdb_id":        693134,
					},
				},
			})
		case r.URL.Path == "/movie/dune-part-two-alt":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"movie": map[string]any{
					"id":      "b-99",
					"title":   "Dune Part 2",
					"slug":    "dune-part-two-alt",
					"poster":  "https://cdn-b.example.org/dune2.jpg",
					"year":    2024,
					"tmdb_id": 693134,
				},
				"episodes": []map[string]any{
					{"number": 1, "title": "HD 1080p", "url": "https://stream-b.example.org/dune2.m3u8", "serverName": "Mirror B"},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srvB.Close()

	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}

	_, err = store.Import([]model.SourceConfig{
		{
			ID:      "src-a",
			Name:    "Source A",
			Enabled: true,
			BaseURL: srvA.URL,
			Endpoints: model.EndpointTemplates{
				HomeURL:   "{baseUrl}/list?page={page}",
				DetailURL: "{baseUrl}/movie/{slug}",
			},
		},
		{
			ID:      "src-b",
			Name:    "Source B",
			Enabled: true,
			BaseURL: "http://127.0.0.1:1", // forced dead primary to test mirror failover
			Mirrors: []string{srvB.URL},
			Endpoints: model.EndpointTemplates{
				SearchURL: "{baseUrl}/search?q={query}&page={page}",
				DetailURL: "{baseUrl}/movie/{slug}",
			},
		},
	})
	if err != nil {
		t.Fatalf("Import: %v", err)
	}

	eng := NewScraperEngine(store, true, "")
	list := eng.FetchCategory(context.Background(), "home", 1)
	if len(list) != 1 {
		t.Fatalf("expected 1 home movie, got %d", len(list))
	}
	if list[0].Thumbnail != "https://cdn-a.example.org/img/dune2.jpg" {
		t.Fatalf("expected CDN prefix resolved, got %q", list[0].Thumbnail)
	}

	details := eng.FetchMovieDetails(context.Background(), "hanh-tinh-cat-2")
	if len(details) != 2 {
		t.Fatalf("expected 2 matched source details across slug mismatch + mirror failover, got %d", len(details))
	}
	if strings.Contains(details[0].Description, "<p>") || !strings.Contains(details[0].Description, "Epic & sci-fi sequel") {
		t.Fatalf("unexpected cleaned description: %q", details[0].Description)
	}
	if details[0].Episodes[0].ServerName != "Source A - VIP #1" {
		t.Fatalf("expected Source A prefix, got %q", details[0].Episodes[0].ServerName)
	}
	if details[1].Episodes[0].ServerName != "Source B - Mirror B" {
		t.Fatalf("expected Source B prefix, got %q", details[1].Episodes[0].ServerName)
	}
}

func TestValidateTargetURL_BlocksPrivateByDefault(t *testing.T) {
	if err := ValidateTargetURL("http://127.0.0.1:8080/api", false, ""); err == nil {
		t.Fatal("expected loopback url to be blocked when allowLocal=false")
	}
	if err := ValidateTargetURL("http://127.0.0.1:8090/demo/mirror-a/list", false, "http://127.0.0.1:8090"); err != nil {
		t.Fatalf("expected self demo route allowed, got %v", err)
	}
	if err := ValidateTargetURL("http://127.0.0.1:8080/api", true, ""); err != nil {
		t.Fatalf("expected local url allowed when allowLocal=true, got %v", err)
	}
}
