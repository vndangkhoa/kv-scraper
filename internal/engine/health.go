package engine

import (
	"context"
	"strings"
	"sync"
	"time"

	"kv-scraper/internal/model"
)

const healthCacheTTL = 2 * time.Minute

func (e *ScraperEngine) InvalidateHealth(id string) {
	if id == "" {
		return
	}
	e.healthMu.Lock()
	delete(e.healthCache, id)
	e.healthMu.Unlock()
}

func (e *ScraperEngine) InvalidateAllHealth() {
	e.healthMu.Lock()
	e.healthCache = make(map[string]model.SourceHealth)
	e.healthMu.Unlock()
}

// CheckSourceHealth runs a live connectivity probe (page 1) capped at 10 seconds
// for one configured source and caches the result.
func (e *ScraperEngine) CheckSourceHealth(ctx context.Context, src model.SourceConfig) model.SourceHealth {
	now := time.Now().UTC()
	h := model.SourceHealth{
		ID:        src.ID,
		Name:      src.Name,
		Enabled:   src.Enabled,
		CheckedAt: now,
	}

	if !src.Enabled {
		h.Status = "disabled"
		e.storeHealth(h)
		return h
	}

	if strings.TrimSpace(src.Endpoints.HomeURL) == "" && strings.TrimSpace(src.Endpoints.CategoryURL) == "" {
		h.Status = "error"
		h.Error = "no homeUrl or categoryUrl configured"
		e.storeHealth(h)
		return h
	}

	probeCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	start := time.Now()
	items, _, err := e.fetchSourceCategory(probeCtx, src, "home", 1)
	h.LatencyMs = time.Since(start).Milliseconds()

	if err != nil {
		h.Status = "error"
		h.Error = err.Error()
	} else if len(items) == 0 {
		h.Status = "empty"
		h.ItemCount = 0
	} else {
		h.Status = "healthy"
		h.ItemCount = len(items)
	}

	e.storeHealth(h)
	return h
}

func (e *ScraperEngine) storeHealth(h model.SourceHealth) {
	e.healthMu.Lock()
	if e.healthCache == nil {
		e.healthCache = make(map[string]model.SourceHealth)
	}
	e.healthCache[h.ID] = h
	e.healthMu.Unlock()
}

// CheckAllHealth returns per-source health ordered alongside store.List().
// Results cached within healthCacheTTL are reused unless forceRefresh is true.
func (e *ScraperEngine) CheckAllHealth(ctx context.Context, forceRefresh bool) []model.SourceHealth {
	sources := e.store.List()
	results := make([]model.SourceHealth, len(sources))
	var wg sync.WaitGroup

	for i, src := range sources {
		if !forceRefresh {
			e.healthMu.RLock()
			cached, ok := e.healthCache[src.ID]
			e.healthMu.RUnlock()
			if ok && cached.Enabled == src.Enabled && time.Since(cached.CheckedAt) < healthCacheTTL {
				results[i] = cached
				continue
			}
		}

		wg.Add(1)
		go func(idx int, sc model.SourceConfig) {
			defer wg.Done()
			results[idx] = e.CheckSourceHealth(ctx, sc)
		}(i, src)
	}
	wg.Wait()

	return results
}
