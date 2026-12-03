package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"kv-scraper/internal/api"
	"kv-scraper/internal/demo"
	"kv-scraper/internal/engine"
)

func main() {
	port := getEnv("PORT", "8090")
	dataDir := getEnv("DATA_DIR", "/app/data")
	adminToken := strings.TrimSpace(os.Getenv("ADMIN_TOKEN"))
	allowLocal := strings.EqualFold(os.Getenv("ALLOW_LOCAL_URLS"), "true")
	selfBaseURL := getEnv("SELF_BASE_URL", "http://127.0.0.1:"+port)
	publicURL := strings.TrimRight(strings.TrimSpace(os.Getenv("PUBLIC_URL")), "/")
	defaultGitHost := strings.TrimSpace(os.Getenv("DEFAULT_GIT_HOST"))

	store, err := engine.NewStore(dataDir)
	if err != nil {
		log.Fatalf("init store failed: %v", err)
	}

	eng := engine.NewScraperEngine(store, allowLocal, selfBaseURL)
	syncMgr, err := engine.NewSyncManager(dataDir, eng, allowLocal)
	if err != nil {
		log.Fatalf("init sync manager failed: %v", err)
	}
	syncMgr.SetDefaultGitHost(defaultGitHost)
	syncMgr.SeedDefaultIfEmpty(context.Background(), os.Getenv("SOURCES_URL"), os.Getenv("SOURCES_TOKEN"))

	syncCtx, syncCancel := context.WithCancel(context.Background())
	defer syncCancel()
	syncMgr.StartAutoSync(syncCtx)

	mux := http.NewServeMux()
	demo.RegisterDemoRoutes(mux)
	api.RegisterHandlers(mux, eng, syncMgr, adminToken, selfBaseURL, publicURL)

	srv := &http.Server{
		Addr:         ":" + port,
		Handler:      api.WithCORS(mux),
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 90 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		log.Printf("kv-scraper listening on :%s (dataDir=%s, adminAuth=%v, allowLocal=%v)", port, dataDir, adminToken != "", allowLocal)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server error: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}

func getEnv(k, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return fallback
}
