package engine

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"kv-scraper/internal/model"
)

const (
	defaultUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Safari/537.36"
	maxResponseBytes = 8 << 20
)

// ScraperEngine runs generic REST JSON scrapers configured via SourceConfig.
type ScraperEngine struct {
	store       *Store
	allowLocal  bool
	selfBaseURL string
	transport   *http.Transport
	healthMu    sync.RWMutex
	healthCache map[string]model.SourceHealth
}

func NewScraperEngine(store *Store, allowLocal bool, selfBaseURL string) *ScraperEngine {
	tr := &http.Transport{
		TLSClientConfig:     &tls.Config{InsecureSkipVerify: true},
		MaxIdleConns:        100,
		MaxIdleConnsPerHost: 20,
		IdleConnTimeout:     60 * time.Second,
	}
	return &ScraperEngine{
		store:       store,
		allowLocal:  allowLocal,
		selfBaseURL: strings.TrimRight(selfBaseURL, "/"),
		transport:   tr,
		healthCache: make(map[string]model.SourceHealth),
	}
}

func (e *ScraperEngine) Store() *Store {
	return e.store
}

// ValidateSource ensures all configured URLs comply with SSRF policy before saving or testing.
func (e *ScraperEngine) ValidateSource(src model.SourceConfig) error {
	if strings.TrimSpace(src.Name) == "" {
		return fmt.Errorf("source name is required")
	}
	if strings.TrimSpace(src.BaseURL) == "" {
		return fmt.Errorf("baseUrl is required")
	}
	if err := ValidateTargetURL(src.BaseURL, e.allowLocal, e.selfBaseURL); err != nil {
		return fmt.Errorf("invalid baseUrl: %w", err)
	}
	for _, m := range src.Mirrors {
		if m == "" {
			continue
		}
		if err := ValidateTargetURL(m, e.allowLocal, e.selfBaseURL); err != nil {
			return fmt.Errorf("invalid mirror %q: %w", m, err)
		}
	}
	epList := []string{
		src.Endpoints.HomeURL,
		src.Endpoints.ListURL,
		src.Endpoints.CountryURL,
		src.Endpoints.CategoryURL,
		src.Endpoints.SearchURL,
		src.Endpoints.DetailURL,
		src.Endpoints.EpisodeDetailURL,
		src.Endpoints.GenresURL,
		src.Endpoints.CountriesURL,
	}
	for _, tmpl := range epList {
		if err := e.validateEndpointTemplate(src, tmpl); err != nil {
			return err
		}
	}
	for _, tmpl := range src.Endpoints.CategoryRoutes {
		if err := e.validateEndpointTemplate(src, tmpl); err != nil {
			return err
		}
	}
	return nil
}

func (e *ScraperEngine) validateEndpointTemplate(src model.SourceConfig, tmpl string) error {
	tmpl = strings.TrimSpace(tmpl)
	if tmpl == "" {
		return nil
	}
	rendered := renderURLTemplate(tmpl, src.BaseURL, map[string]string{
		"category":      "action",
		"country":       "us",
		"slug":          "sample",
		"query":         "sample",
		"page":          "1",
		"movieId":       "1",
		"episodeSlug":   "ep-1",
		"episodeId":     "1",
		"episodeNumber": "1",
	})
	return ValidateTargetURL(rendered, e.allowLocal, e.selfBaseURL)
}

func (e *ScraperEngine) FetchCategory(ctx context.Context, category string, page int) []model.RophimMovie {
	if page < 1 {
		page = 1
	}
	sources := e.store.Enabled()
	if len(sources) == 0 {
		return []model.RophimMovie{}
	}

	results := make([][]model.RophimMovie, len(sources))
	var wg sync.WaitGroup
	for i, src := range sources {
		wg.Add(1)
		go func(idx int, sc model.SourceConfig) {
			defer wg.Done()
			items, _, err := e.fetchSourceCategory(ctx, sc, category, page)
			if err == nil && len(items) > 0 {
				results[idx] = items
			}
		}(i, src)
	}
	wg.Wait()

	var all []model.RophimMovie
	for _, list := range results {
		all = append(all, list...)
	}
	if all == nil {
		return []model.RophimMovie{}
	}
	return all
}

func (e *ScraperEngine) FetchCountry(ctx context.Context, country string, page int) []model.RophimMovie {
	if page < 1 {
		page = 1
	}
	sources := e.store.Enabled()
	if len(sources) == 0 {
		return []model.RophimMovie{}
	}

	results := make([][]model.RophimMovie, len(sources))
	var wg sync.WaitGroup
	for i, src := range sources {
		wg.Add(1)
		go func(idx int, sc model.SourceConfig) {
			defer wg.Done()
			tmpl := strings.TrimSpace(sc.Endpoints.CountryURL)
			if tmpl == "" {
				tmpl = strings.TrimSpace(sc.Endpoints.CategoryURL)
			}
			if tmpl == "" {
				return
			}
			items, _, err := e.fetchListTemplate(ctx, sc, tmpl, map[string]string{
				"country":  country,
				"category": country,
				"page":     strconv.Itoa(page),
			})
			if err == nil && len(items) > 0 {
				results[idx] = items
			}
		}(i, src)
	}
	wg.Wait()

	var all []model.RophimMovie
	for _, list := range results {
		all = append(all, list...)
	}
	if all == nil {
		return []model.RophimMovie{}
	}
	return all
}

func (e *ScraperEngine) Search(ctx context.Context, query string, page int) []model.RophimMovie {
	if page < 1 {
		page = 1
	}
	sources := e.store.Enabled()
	if len(sources) == 0 || strings.TrimSpace(query) == "" {
		return []model.RophimMovie{}
	}

	results := make([][]model.RophimMovie, len(sources))
	var wg sync.WaitGroup
	for i, src := range sources {
		wg.Add(1)
		go func(idx int, sc model.SourceConfig) {
			defer wg.Done()
			items, _, err := e.fetchSourceSearch(ctx, sc, query, page)
			if err == nil && len(items) > 0 {
				results[idx] = items
			}
		}(i, src)
	}
	wg.Wait()

	var all []model.RophimMovie
	for _, list := range results {
		all = append(all, list...)
	}
	if all == nil {
		return []model.RophimMovie{}
	}
	return all
}

// FetchMovieDetails queries all enabled sources in parallel for slug, then searches any
// non-matching source by title/TMDB ID so Clean KV-Netflix receives all servers to deduplicate.
func (e *ScraperEngine) FetchMovieDetails(ctx context.Context, slug string) []model.RophimMovie {
	sources := e.store.Enabled()
	if len(sources) == 0 || strings.TrimSpace(slug) == "" {
		return nil
	}

	direct := make([]*model.RophimMovie, len(sources))
	var wg sync.WaitGroup
	for i, src := range sources {
		wg.Add(1)
		go func(idx int, sc model.SourceConfig) {
			defer wg.Done()
			m, _, err := e.fetchSourceDetail(ctx, sc, slug)
			if err == nil && m != nil {
				direct[idx] = m
			}
		}(i, src)
	}
	wg.Wait()

	var primary *model.RophimMovie
	for _, m := range direct {
		if m != nil {
			primary = m
			break
		}
	}

	if primary != nil {
		// Cross-source fallback when another enabled source uses a different slug or returned 0 episodes.
		var fbWg sync.WaitGroup
		for i, src := range sources {
			if direct[i] != nil && len(direct[i].Episodes) > 0 {
				continue
			}
			fbWg.Add(1)
			go func(idx int, sc model.SourceConfig) {
				defer fbWg.Done()
				matched := e.findMatchingDetailInSource(ctx, sc, primary)
				if matched != nil && (direct[idx] == nil || len(matched.Episodes) > 0) {
					direct[idx] = matched
				}
			}(i, src)
		}
		fbWg.Wait()
	}

	var out []model.RophimMovie
	for _, m := range direct {
		if m != nil {
			out = append(out, *m)
		}
	}
	return out
}

func (e *ScraperEngine) findMatchingDetailInSource(ctx context.Context, src model.SourceConfig, target *model.RophimMovie) *model.RophimMovie {
	var queries []string
	if strings.TrimSpace(target.OriginalTitle) != "" {
		queries = append(queries, target.OriginalTitle)
	}
	if strings.TrimSpace(target.Title) != "" && target.Title != target.OriginalTitle {
		queries = append(queries, target.Title)
	}

	for _, q := range queries {
		items, _, err := e.fetchSourceSearch(ctx, src, q, 1)
		if err != nil || len(items) == 0 {
			continue
		}
		for _, cand := range items {
			if moviesMatch(target, &cand) {
				detail, _, err := e.fetchSourceDetail(ctx, src, cand.Slug)
				if err == nil && detail != nil {
					return detail
				}
			}
		}
	}
	return nil
}

func moviesMatch(a, b *model.RophimMovie) bool {
	if a == nil || b == nil {
		return false
	}
	if a.TMDBID != "" && a.TMDBID != "0" && b.TMDBID == a.TMDBID {
		return true
	}
	if a.IMDbID != "" && b.IMDbID == a.IMDbID {
		return true
	}
	if skA, skB := NormalizeKey(a.Slug), NormalizeKey(b.Slug); skA != "" && skA == skB {
		return compatibleYear(a.Year, b.Year)
	}
	tA1, tA2 := NormalizeKey(a.Title), NormalizeKey(a.OriginalTitle)
	tB1, tB2 := NormalizeKey(b.Title), NormalizeKey(b.OriginalTitle)
	titleMatched := (tA1 != "" && (tA1 == tB1 || tA1 == tB2)) || (tA2 != "" && (tA2 == tB1 || tA2 == tB2))
	return titleMatched && compatibleYear(a.Year, b.Year)
}

func compatibleYear(y1, y2 int) bool {
	if y1 == 0 || y2 == 0 {
		return true
	}
	diff := y1 - y2
	if diff < 0 {
		diff = -diff
	}
	return diff <= 1
}

func (e *ScraperEngine) FetchGenres(ctx context.Context) []model.Category {
	return e.fetchTaxonomy(ctx, func(sc model.SourceConfig) string { return sc.Endpoints.GenresURL })
}

func (e *ScraperEngine) FetchCountries(ctx context.Context) []model.Category {
	return e.fetchTaxonomy(ctx, func(sc model.SourceConfig) string { return sc.Endpoints.CountriesURL })
}

func (e *ScraperEngine) fetchTaxonomy(ctx context.Context, urlFn func(model.SourceConfig) string) []model.Category {
	sources := e.store.Enabled()
	seen := make(map[string]bool)
	var out []model.Category

	for _, sc := range sources {
		tmpl := strings.TrimSpace(urlFn(sc))
		if tmpl == "" {
			continue
		}
		raw, _, err := e.fetchJSONWithMirrors(ctx, sc, tmpl, nil)
		if err != nil {
			continue
		}
		items := extractCategoryList(raw)
		for _, item := range items {
			if item.Slug == "" || seen[item.Slug] {
				continue
			}
			seen[item.Slug] = true
			out = append(out, item)
		}
	}
	if out == nil {
		return []model.Category{}
	}
	return out
}

func extractCategoryList(root any) []model.Category {
	var rawList []any
	switch x := root.(type) {
	case []any:
		rawList = x
	case map[string]any:
		if v, ok := GetByPath(x, "data.items,items,data,results"); ok {
			if arr, ok := v.([]any); ok {
				rawList = arr
			}
		}
	}
	var out []model.Category
	for _, entry := range rawList {
		m, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		name := CoerceString(m["name"])
		if name == "" {
			name = CoerceString(m["title"])
		}
		slug := CoerceString(m["slug"])
		if slug == "" {
			slug = CoerceString(m["id"])
		}
		if name != "" && slug != "" {
			out = append(out, model.Category{Name: name, Slug: slug})
		}
	}
	return out
}

// TestSource probes a SourceConfig live against page 1 and the first discovered movie detail.
func (e *ScraperEngine) TestSource(ctx context.Context, src model.SourceConfig) model.TestReport {
	src = normalizeSourceConfig(src)
	if err := e.ValidateSource(src); err != nil {
		return model.TestReport{OK: false, Error: err.Error()}
	}

	items, listURL, err := e.fetchSourceCategory(ctx, src, "home", 1)
	if err != nil {
		return model.TestReport{OK: false, ListURL: listURL, Error: err.Error()}
	}

	report := model.TestReport{
		OK:        true,
		ListURL:   listURL,
		ItemCount: len(items),
	}
	for i := 0; i < len(items) && i < 5; i++ {
		report.SampleTitles = append(report.SampleTitles, items[i].Title)
	}

	if len(items) > 0 && items[0].Slug != "" && strings.TrimSpace(src.Endpoints.DetailURL) != "" {
		detail, rawRoot, detailURL, err := e.fetchSourceDetailWithRaw(ctx, src, items[0].Slug)
		report.DetailURL = detailURL
		if rawRoot != nil {
			f := src.Fields.WithDefaults()
			report.DetailRootKeys = sortedMapKeys(rawRoot)
			if mv, ok := findMovieMap(f, rawRoot); ok {
				report.DetailMovieKeys = sortedMapKeys(mv)
				report.SampleEpisodeKeys = inspectSampleEpisodeKeys(f, rawRoot, mv)
			} else {
				report.SampleEpisodeKeys = inspectSampleEpisodeKeys(f, rawRoot, nil)
			}
		}
		if err != nil {
			report.Error = "list ok, detail failed: " + err.Error()
			return report
		}
		if detail != nil {
			report.EpisodeCount = len(detail.Episodes)
			seenSrv := make(map[string]bool)
			for _, ep := range detail.Episodes {
				if ep.ServerName != "" && !seenSrv[ep.ServerName] {
					seenSrv[ep.ServerName] = true
					report.Servers = append(report.Servers, ep.ServerName)
				}
			}
		}
	}

	return report
}

func (e *ScraperEngine) fetchSourceCategory(ctx context.Context, src model.SourceConfig, category string, page int) ([]model.RophimMovie, string, error) {
	tmpl := selectCategoryTemplate(src.Endpoints, category)
	if tmpl == "" {
		return nil, "", fmt.Errorf("source %q has no template for category %q", src.Name, category)
	}
	return e.fetchListTemplate(ctx, src, tmpl, map[string]string{
		"category": category,
		"country":  category,
		"page":     strconv.Itoa(page),
	})
}

func (e *ScraperEngine) fetchSourceSearch(ctx context.Context, src model.SourceConfig, query string, page int) ([]model.RophimMovie, string, error) {
	tmpl := strings.TrimSpace(src.Endpoints.SearchURL)
	if tmpl == "" {
		return nil, "", fmt.Errorf("source %q has no searchUrl template", src.Name)
	}
	return e.fetchListTemplate(ctx, src, tmpl, map[string]string{
		"query": query,
		"page":  strconv.Itoa(page),
	})
}

func (e *ScraperEngine) fetchListTemplate(ctx context.Context, src model.SourceConfig, tmpl string, vars map[string]string) ([]model.RophimMovie, string, error) {
	root, usedURL, err := e.fetchJSONWithMirrors(ctx, src, tmpl, vars)
	if err != nil {
		return nil, usedURL, err
	}
	return parseMoviesList(src, root), usedURL, nil
}

func (e *ScraperEngine) fetchSourceDetail(ctx context.Context, src model.SourceConfig, slug string) (*model.RophimMovie, string, error) {
	movie, _, usedURL, err := e.fetchSourceDetailWithRaw(ctx, src, slug)
	return movie, usedURL, err
}

func (e *ScraperEngine) fetchSourceDetailWithRaw(ctx context.Context, src model.SourceConfig, slug string) (*model.RophimMovie, any, string, error) {
	tmpl := strings.TrimSpace(src.Endpoints.DetailURL)
	if tmpl == "" {
		return nil, nil, "", fmt.Errorf("source %q has no detailUrl template", src.Name)
	}
	root, usedURL, err := e.fetchJSONWithMirrors(ctx, src, tmpl, map[string]string{
		"slug": slug,
	})
	if err != nil {
		return nil, nil, usedURL, err
	}
	movie := parseMovieDetail(src, slug, root)
	if movie == nil {
		return nil, root, usedURL, fmt.Errorf("movie not found in response")
	}
	if len(movie.Episodes) == 0 && strings.TrimSpace(src.Endpoints.EpisodeDetailURL) != "" {
		if eps := e.resolveTwoStepEpisodes(ctx, src, movie, root); len(eps) > 0 {
			movie.Episodes = eps
		}
	}
	return movie, root, usedURL, nil
}

func selectCategoryTemplate(ep model.EndpointTemplates, category string) string {
	cat := strings.TrimSpace(category)
	if ep.CategoryRoutes != nil {
		if custom, ok := ep.CategoryRoutes[cat]; ok && strings.TrimSpace(custom) != "" {
			return custom
		}
	}
	if cat == "" || cat == "home" {
		if strings.TrimSpace(ep.HomeURL) != "" {
			return ep.HomeURL
		}
	}
	for _, s := range ep.ListSlugs {
		if s == cat && strings.TrimSpace(ep.ListURL) != "" {
			return ep.ListURL
		}
	}
	for _, s := range ep.CountrySlugs {
		if s == cat && strings.TrimSpace(ep.CountryURL) != "" {
			return ep.CountryURL
		}
	}
	if strings.TrimSpace(ep.CategoryURL) != "" {
		return ep.CategoryURL
	}
	return ep.HomeURL
}

func (e *ScraperEngine) fetchJSONWithMirrors(ctx context.Context, src model.SourceConfig, tmpl string, vars map[string]string) (any, string, error) {
	bases := append([]string{src.BaseURL}, src.Mirrors...)
	timeout := time.Duration(src.TimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	client := &http.Client{
		Transport: e.transport,
		Timeout:   timeout,
	}

	var lastURL string
	var lastErr error
	for _, base := range bases {
		if strings.TrimSpace(base) == "" {
			continue
		}
		targetURL := renderURLTemplate(tmpl, base, vars)
		lastURL = targetURL
		if err := ValidateTargetURL(targetURL, e.allowLocal, e.selfBaseURL); err != nil {
			lastErr = err
			continue
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
		if err != nil {
			lastErr = err
			continue
		}
		req.Header.Set("User-Agent", defaultUserAgent)
		req.Header.Set("Accept", "application/json, text/plain, */*")
		req.Header.Set("Referer", base+"/")
		for k, v := range src.Headers {
			if strings.TrimSpace(k) != "" {
				req.Header.Set(k, v)
			}
		}

		resp, err := client.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
		_ = resp.Body.Close()
		if readErr != nil {
			lastErr = readErr
			continue
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			lastErr = fmt.Errorf("upstream status %d from %s", resp.StatusCode, targetURL)
			continue
		}

		var decoded any
		if err := json.Unmarshal(body, &decoded); err != nil {
			lastErr = fmt.Errorf("invalid json from %s: %w", targetURL, err)
			continue
		}
		return decoded, targetURL, nil
	}

	if lastErr == nil {
		lastErr = fmt.Errorf("no valid baseUrl or mirrors")
	}
	return nil, lastURL, lastErr
}

func renderURLTemplate(tmpl, baseURL string, vars map[string]string) string {
	cleanBase := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	out := strings.TrimSpace(tmpl)
	if strings.Contains(out, "{baseUrl}") {
		out = strings.ReplaceAll(out, "{baseUrl}", cleanBase)
	} else if !strings.HasPrefix(out, "http://") && !strings.HasPrefix(out, "https://") {
		out = cleanBase + "/" + strings.TrimLeft(out, "/")
	}

	for k, v := range vars {
		token := "{" + k + "}"
		var encoded string
		if k == "query" {
			encoded = url.QueryEscape(v)
		} else {
			encoded = url.PathEscape(v)
		}
		out = strings.ReplaceAll(out, token, encoded)
	}
	return out
}

func parseMoviesList(src model.SourceConfig, root any) []model.RophimMovie {
	f := src.Fields.WithDefaults()
	imgBase := resolveImageBase(src, root, f)

	var rawItems []any
	if arr, ok := root.([]any); ok {
		rawItems = arr
	} else if val, ok := GetByPath(root, f.ListItemsPath); ok {
		if arr, ok := val.([]any); ok {
			rawItems = arr
		}
	}

	movies := make([]model.RophimMovie, 0, len(rawItems))
	for _, entry := range rawItems {
		itemMap, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		movie := mapMovieObject(src, f, imgBase, itemMap)
		if movie.Title == "" && movie.Slug == "" {
			continue
		}
		if movie.ID == "" {
			movie.ID = fmt.Sprintf("%s-%s", src.ID, movie.Slug)
		}
		movies = append(movies, movie)
	}
	return movies
}

func findMovieMap(f model.FieldMapping, root any) (map[string]any, bool) {
	if val, ok := GetByPath(root, f.DetailMoviePath); ok {
		if m, ok := val.(map[string]any); ok {
			return m, true
		}
	}
	if m, ok := root.(map[string]any); ok {
		if _, hasTitle := GetByPath(m, f.Title); hasTitle {
			return m, true
		}
		if _, hasSlug := GetByPath(m, f.Slug); hasSlug {
			return m, true
		}
	}
	return nil, false
}

func parseMovieDetail(src model.SourceConfig, fallbackSlug string, root any) *model.RophimMovie {
	f := src.Fields.WithDefaults()
	imgBase := resolveImageBase(src, root, f)

	movieMap, ok := findMovieMap(f, root)
	if !ok || movieMap == nil {
		return nil
	}

	movie := mapMovieObject(src, f, imgBase, movieMap)
	if movie.Slug == "" {
		movie.Slug = fallbackSlug
	}
	if movie.Title == "" && movie.Slug == "" {
		return nil
	}
	if movie.ID == "" {
		movie.ID = fmt.Sprintf("%s-%s", src.ID, movie.Slug)
	}

	movie.Episodes = extractEpisodesFromCandidates(src, f, root, movieMap)

	return &movie
}

func extractEpisodesFromCandidates(src model.SourceConfig, f model.FieldMapping, root any, movieMap map[string]any) []model.Episode {
	seen := make(map[string]bool)
	var rawCandidates []any
	addCandidate := func(v any) {
		if v == nil || isZeroValue(v) {
			return
		}
		rawCandidates = append(rawCandidates, v)
	}

	for _, cand := range strings.Split(f.DetailEpisodesPath, ",") {
		p := strings.TrimSpace(cand)
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		if v, ok := GetByPath(root, p); ok {
			addCandidate(v)
		}
	}
	for _, key := range []string{"episodes", "servers", "seasons", "links", "sources", "streams"} {
		if v, exists := movieMap[key]; exists {
			addCandidate(v)
		}
	}
	if arr, ok := root.([]any); ok {
		addCandidate(arr)
	}

	for _, cand := range rawCandidates {
		if eps := parseEpisodes(src, f, cand, "", 0); len(eps) > 0 {
			return eps
		}
	}
	return nil
}

func resolveImageBase(src model.SourceConfig, root any, f model.FieldMapping) string {
	if strings.TrimSpace(src.ImageBaseURL) != "" {
		return strings.TrimRight(strings.TrimSpace(src.ImageBaseURL), "/")
	}
	if v, ok := GetByPath(root, f.ImageDomainPath); ok {
		if s := CoerceString(v); s != "" {
			return strings.TrimRight(s, "/")
		}
	}
	return src.BaseURL
}

func mapMovieObject(src model.SourceConfig, f model.FieldMapping, imgBase string, m map[string]any) model.RophimMovie {
	idVal, _ := GetByPath(m, f.ID)
	slugVal, _ := GetByPath(m, f.Slug)
	titleVal, _ := GetByPath(m, f.Title)
	origVal, _ := GetByPath(m, f.OriginalTitle)
	descVal, _ := GetByPath(m, f.Description)
	thumbVal, _ := GetByPath(m, f.Thumbnail)
	backVal, _ := GetByPath(m, f.Backdrop)
	yearVal, _ := GetByPath(m, f.Year)
	qualVal, _ := GetByPath(m, f.Quality)
	langVal, _ := GetByPath(m, f.Lang)
	timeVal, _ := GetByPath(m, f.Time)
	dirVal, _ := GetByPath(m, f.Director)
	castVal, _ := GetByPath(m, f.Cast)
	catVal, _ := GetByPath(m, f.Category)
	countryVal, _ := GetByPath(m, f.Country)
	trailerVal, _ := GetByPath(m, f.TrailerURL)
	tmdbVal, _ := GetByPath(m, f.TMDBID)
	imdbVal, _ := GetByPath(m, f.IMDbID)

	thumb := ResolveMediaURL(CoerceString(thumbVal), imgBase, src.BaseURL)
	backdrop := ResolveMediaURL(CoerceString(backVal), imgBase, src.BaseURL)
	if thumb == "" {
		thumb = backdrop
	}
	if backdrop == "" {
		backdrop = thumb
	}

	tmdb := CoerceString(tmdbVal)
	if tmdb == "0" {
		tmdb = ""
	}

	return model.RophimMovie{
		ID:            CoerceString(idVal),
		Slug:          CoerceString(slugVal),
		Title:         CoerceString(titleVal),
		OriginalTitle: CoerceString(origVal),
		Description:   StripHTML(CoerceString(descVal)),
		Thumbnail:     thumb,
		Backdrop:      backdrop,
		Year:          CoerceInt(yearVal),
		Quality:       CoerceString(qualVal),
		Lang:          CoerceString(langVal),
		Time:          CoerceString(timeVal),
		Director:      CoerceString(dirVal),
		Cast:          CoerceStringSlice(castVal),
		Genre:         CoerceString(catVal),
		Category:      CoerceString(catVal),
		Country:       CoerceString(countryVal),
		TrailerURL:    CoerceString(trailerVal),
		TMDBID:        tmdb,
		IMDbID:        CoerceString(imdbVal),
		Provider:      src.Name,
	}
}

func parseEpisodes(src model.SourceConfig, f model.FieldMapping, raw any, inheritedServer string, depth int) []model.Episode {
	if raw == nil || depth > 3 {
		return nil
	}

	switch node := raw.(type) {
	case map[string]any:
		// Single direct episode map
		if hasStreamOrEmbed(node, f) {
			srv := flatEpisodeServerName(src, node, inheritedServer)
			if ep, ok := mapSingleEpisode(src, f, prefixServerName(src.Name, srv), 0, node); ok {
				return []model.Episode{ep}
			}
			return nil
		}
		// Single server group map { server_name: ..., server_data: ... }
		if srvItemsRaw, hasSrvItems := GetByPath(node, f.ServerItems); hasSrvItems && !isEpisodeFirstNode(node, f) {
			if srvItems := toAnySlice(srvItemsRaw); len(srvItems) > 0 {
				srvName := CoerceString(firstPath(node, f.ServerName))
				if srvName == "" {
					srvName = inheritedServer
				}
				if srvName == "" {
					srvName = "Server"
				}
				return parseEpisodes(src, f, srvItems, srvName, depth+1)
			}
		}
		// Object-keyed map (e.g. {"VIP #1": [...]} or {"1": {...}, "2": {...}})
		var out []model.Episode
		for _, k := range orderedMapKeys(node) {
			val := node[k]
			nextServer := inheritedServer
			switch strings.ToLower(k) {
			case "data", "items", "list", "results", "episodes", "servers", "seasons":
				// generic wrapper key keeps inheritedServer
			default:
				if _, numErr := strconv.Atoi(k); numErr != nil {
					nextServer = k
				}
			}
			out = append(out, parseEpisodes(src, f, val, nextServer, depth+1)...)
		}
		return out

	case []any:
		if len(node) == 0 {
			return nil
		}
		var out []model.Episode
		for idx, entry := range node {
			m, ok := entry.(map[string]any)
			if !ok {
				continue
			}

			// 1) Episode-first nested links/sources/streams/servers
			if isEpisodeFirstNode(m, f) {
				if eps := parseEpisodeFirstEntry(src, f, m, idx, inheritedServer); len(eps) > 0 {
					out = append(out, eps...)
					continue
				}
			}

			// 2) Grouped server or season entry
			if srvItemsRaw, hasSrvItems := GetByPath(m, f.ServerItems); hasSrvItems {
				if srvItems := toAnySlice(srvItemsRaw); len(srvItems) > 0 {
					srvName := CoerceString(firstPath(m, f.ServerName))
					if srvName == "" {
						srvName = inheritedServer
					}
					if srvName == "" {
						srvName = "Server"
					}
					out = append(out, parseEpisodes(src, f, srvItems, srvName, depth+1)...)
					continue
				}
			}

			// 3) Flat episode entry
			srvName := flatEpisodeServerName(src, m, inheritedServer)
			if ep, valid := mapSingleEpisode(src, f, prefixServerName(src.Name, srvName), len(out), m); valid {
				out = append(out, ep)
			}
		}
		return out
	default:
		return nil
	}
}

func flatEpisodeServerName(src model.SourceConfig, m map[string]any, inheritedServer string) string {
	if custom := strings.TrimSpace(src.Fields.ServerName); custom != "" {
		if s := CoerceString(firstPath(m, custom)); s != "" {
			return s
		}
	}
	if s := CoerceString(firstPath(m, "server_name,serverName,server,label")); s != "" {
		return s
	}
	if inheritedServer != "" {
		return inheritedServer
	}
	return "Default"
}

func isEpisodeFirstNode(m map[string]any, f model.FieldMapping) bool {
	if _, hasSrvData := m["server_data"]; hasSrvData {
		return false
	}
	for _, key := range []string{"links", "sources", "streams"} {
		if v, ok := m[key]; ok && !isZeroValue(v) {
			return true
		}
	}
	if v, ok := m["servers"]; ok && !isZeroValue(v) {
		if hasEpisodeIdentity(m) && CoerceString(firstPath(m, "server_name,serverName")) == "" {
			return true
		}
	}
	return false
}

func hasEpisodeIdentity(m map[string]any) bool {
	for _, k := range []string{"number", "episode_number", "episodeNumber", "episode", "ep", "slug"} {
		if v, ok := m[k]; ok && !isZeroValue(v) {
			return true
		}
	}
	return false
}

func hasStreamOrEmbed(m map[string]any, f model.FieldMapping) bool {
	if CoerceString(firstPath(m, f.EpisodeStream)) != "" {
		return true
	}
	return CoerceString(firstPath(m, f.EpisodeEmbed)) != ""
}

func parseEpisodeFirstEntry(src model.SourceConfig, f model.FieldMapping, m map[string]any, idx int, inheritedServer string) []model.Episode {
	epNum := extractEpisodeNumber(m, f, idx)
	epName := CoerceString(firstPath(m, f.EpisodeName))
	if epName == "" {
		epName = fmt.Sprintf("Tập %d", epNum)
	}
	outerSubs := parseSubtitles(f, m)

	var linksRaw any
	for _, key := range []string{"links", "sources", "streams", "servers"} {
		if v, ok := m[key]; ok && !isZeroValue(v) {
			linksRaw = v
			break
		}
	}

	var out []model.Episode
	var collect func(rawLinks any, srvHint string)
	collect = func(rawLinks any, srvHint string) {
		switch node := rawLinks.(type) {
		case []any:
			for i, item := range node {
				lm, ok := item.(map[string]any)
				if !ok {
					continue
				}
				srvName := CoerceString(firstPath(lm, f.ServerName))
				if srvName == "" {
					srvName = srvHint
				}
				if srvName == "" {
					srvName = fmt.Sprintf("Server %d", i+1)
				}
				ep, valid := mapSingleEpisode(src, f, prefixServerName(src.Name, srvName), idx, lm)
				if !valid {
					continue
				}
				ep.Number = epNum
				ep.Title = epName
				if len(ep.Subtitles) == 0 && len(outerSubs) > 0 {
					ep.Subtitles = outerSubs
				}
				out = append(out, ep)
			}
		case map[string]any:
			for _, k := range orderedMapKeys(node) {
				val := node[k]
				nextHint := srvHint
				if _, numErr := strconv.Atoi(k); numErr != nil {
					nextHint = k
				}
				switch sub := val.(type) {
				case map[string]any:
					srvName := CoerceString(firstPath(sub, f.ServerName))
					if srvName == "" {
						srvName = nextHint
					}
					if srvName == "" {
						srvName = "Server"
					}
					ep, valid := mapSingleEpisode(src, f, prefixServerName(src.Name, srvName), idx, sub)
					if valid {
						ep.Number = epNum
						ep.Title = epName
						if len(ep.Subtitles) == 0 && len(outerSubs) > 0 {
							ep.Subtitles = outerSubs
						}
						out = append(out, ep)
					}
				case []any:
					collect(sub, nextHint)
				}
			}
		}
	}
	collect(linksRaw, inheritedServer)
	return out
}

func toAnySlice(raw any) []any {
	switch x := raw.(type) {
	case []any:
		return x
	case map[string]any:
		keys := orderedMapKeys(x)
		out := make([]any, 0, len(keys))
		for _, k := range keys {
			out = append(out, x[k])
		}
		return out
	default:
		return nil
	}
}

func orderedMapKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	allInt := len(m) > 0
	for k := range m {
		keys = append(keys, k)
		if _, err := strconv.Atoi(k); err != nil {
			allInt = false
		}
	}
	if allInt {
		sort.Slice(keys, func(i, j int) bool {
			a, _ := strconv.Atoi(keys[i])
			b, _ := strconv.Atoi(keys[j])
			return a < b
		})
	} else {
		sort.Strings(keys)
	}
	return keys
}

func extractEpisodeNumber(m map[string]any, f model.FieldMapping, idx int) int {
	for _, k := range []string{"number", "episode_number", "episodeNumber", "episode", "ep", "sort_order", "order"} {
		if v, ok := m[k]; ok {
			if n := CoerceInt(v); n > 0 {
				return n
			}
		}
	}
	name := CoerceString(firstPath(m, f.EpisodeName))
	return ParseEpisodeNumber(name, idx)
}

func resolvePlayableURL(raw, baseURL string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://") {
		return raw
	}
	if strings.HasPrefix(raw, "//") || strings.HasPrefix(raw, "/") {
		return ResolveMediaURL(raw, "", baseURL)
	}
	return raw
}

func parseSubtitles(f model.FieldMapping, m map[string]any) []model.SubtitleTrack {
	subRaw, ok := GetByPath(m, f.EpisodeSubtitles)
	if !ok {
		return nil
	}
	subArr, ok := subRaw.([]any)
	if !ok {
		return nil
	}
	var subs []model.SubtitleTrack
	for _, sEntry := range subArr {
		sMap, ok := sEntry.(map[string]any)
		if !ok {
			continue
		}
		sURL := CoerceString(firstPath(sMap, "url,src,file,link"))
		if sURL == "" {
			continue
		}
		def, _ := sMap["default"].(bool)
		subs = append(subs, model.SubtitleTrack{
			Label:   CoerceString(firstPath(sMap, "label,name,title,lang")),
			Lang:    CoerceString(firstPath(sMap, "lang,language,code")),
			URL:     sURL,
			Default: def,
		})
	}
	return subs
}

func mapSingleEpisode(src model.SourceConfig, f model.FieldMapping, serverName string, idx int, m map[string]any) (model.Episode, bool) {
	num := extractEpisodeNumber(m, f, idx)
	name := CoerceString(firstPath(m, f.EpisodeName))
	if name == "" {
		name = fmt.Sprintf("Tập %d", num)
	}
	streamURL := resolvePlayableURL(CoerceString(firstPath(m, f.EpisodeStream)), src.BaseURL)
	embedURL := resolvePlayableURL(CoerceString(firstPath(m, f.EpisodeEmbed)), src.BaseURL)
	if streamURL == "" {
		streamURL = embedURL
	}
	if streamURL == "" && embedURL == "" {
		return model.Episode{}, false
	}

	return model.Episode{
		Number:     num,
		Title:      name,
		URL:        streamURL,
		ServerName: serverName,
		EmbedURL:   embedURL,
		Subtitles:  parseSubtitles(f, m),
	}, true
}

type episodeStub struct {
	epID     string
	epSlug   string
	epNum    int
	epName   string
	srvName  string
}

func (e *ScraperEngine) resolveTwoStepEpisodes(ctx context.Context, src model.SourceConfig, movie *model.RophimMovie, root any) []model.Episode {
	f := src.Fields.WithDefaults()
	stubs := collectEpisodeStubs(f, root)
	if len(stubs) == 0 {
		return nil
	}
	const maxStubs = 60
	if len(stubs) > maxStubs {
		stubs = stubs[:maxStubs]
	}

	results := make([][]model.Episode, len(stubs))
	sem := make(chan struct{}, 6)
	var wg sync.WaitGroup
	for i, st := range stubs {
		wg.Add(1)
		go func(idx int, stub episodeStub) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			epRoot, _, err := e.fetchJSONWithMirrors(ctx, src, src.Endpoints.EpisodeDetailURL, map[string]string{
				"slug":          movie.Slug,
				"movieId":       movie.ID,
				"episodeSlug":   stub.epSlug,
				"episodeId":     stub.epID,
				"episodeNumber": strconv.Itoa(stub.epNum),
			})
			if err != nil || epRoot == nil {
				return
			}
			srv := stub.srvName
			if srv == "" {
				srv = "Default"
			}
			eps := parseEpisodes(src, f, epRoot, srv, 0)
			if len(eps) == 0 {
				if m, ok := epRoot.(map[string]any); ok {
					for _, wrap := range []string{"data", "item", "episode", "result"} {
						if sub, exists := m[wrap]; exists {
							if subEps := parseEpisodes(src, f, sub, srv, 0); len(subEps) > 0 {
								eps = subEps
								break
							}
						}
					}
				}
			}
			for k := range eps {
				if stub.epNum > 0 && (eps[k].Number <= 0 || eps[k].Number == 1) {
					eps[k].Number = stub.epNum
				}
				if stub.epName != "" && (eps[k].Title == "" || strings.HasPrefix(eps[k].Title, "Tập ")) {
					eps[k].Title = stub.epName
				}
			}
			results[idx] = eps
		}(i, st)
	}
	wg.Wait()

	var out []model.Episode
	seen := make(map[string]bool)
	for _, list := range results {
		for _, ep := range list {
			key := fmt.Sprintf("%d|%s|%s", ep.Number, ep.ServerName, ep.URL)
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, ep)
		}
	}
	return out
}

func collectEpisodeStubs(f model.FieldMapping, root any) []episodeStub {
	var stubs []episodeStub
	var walk func(raw any, srvHint string, depth int)
	walk = func(raw any, srvHint string, depth int) {
		if raw == nil || depth > 3 {
			return
		}
		switch node := raw.(type) {
		case []any:
			for i, item := range node {
				m, ok := item.(map[string]any)
				if !ok {
					continue
				}
				if srvItemsRaw, has := GetByPath(m, f.ServerItems); has {
					if items := toAnySlice(srvItemsRaw); len(items) > 0 {
						srv := CoerceString(firstPath(m, f.ServerName))
						if srv == "" {
							srv = srvHint
						}
						walk(items, srv, depth+1)
						continue
					}
				}
				epID := CoerceString(firstPath(m, "id,_id,episode_id,episodeId"))
				epSlug := CoerceString(firstPath(m, "slug,episode_slug,episodeSlug,id,_id"))
				if epID == "" && epSlug == "" {
					continue
				}
				epNum := extractEpisodeNumber(m, f, i)
				epName := CoerceString(firstPath(m, f.EpisodeName))
				srv := CoerceString(firstPath(m, f.ServerName))
				if srv == "" {
					srv = srvHint
				}
				stubs = append(stubs, episodeStub{
					epID:    epID,
					epSlug:  epSlug,
					epNum:   epNum,
					epName:  epName,
					srvName: srv,
				})
			}
		case map[string]any:
			for _, k := range orderedMapKeys(node) {
				nextSrv := srvHint
				switch strings.ToLower(k) {
				case "data", "items", "list", "results", "episodes", "servers", "seasons":
				default:
					if _, err := strconv.Atoi(k); err != nil {
						nextSrv = k
					}
				}
				walk(node[k], nextSrv, depth+1)
			}
		}
	}

	for _, cand := range strings.Split(f.DetailEpisodesPath, ",") {
		p := strings.TrimSpace(cand)
		if p == "" {
			continue
		}
		if v, ok := GetByPath(root, p); ok && !isZeroValue(v) {
			walk(v, "", 0)
			if len(stubs) > 0 {
				return stubs
			}
		}
	}
	return stubs
}

func sortedMapKeys(raw any) []string {
	m, ok := raw.(map[string]any)
	if !ok || len(m) == 0 {
		return nil
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func inspectSampleEpisodeKeys(f model.FieldMapping, root any, movieMap map[string]any) []string {
	var findFirstMap func(v any, depth int) map[string]any
	findFirstMap = func(v any, depth int) map[string]any {
		if v == nil || depth > 3 {
			return nil
		}
		switch node := v.(type) {
		case []any:
			for _, el := range node {
				if m, ok := el.(map[string]any); ok {
					for _, nestedKey := range []string{"server_data", "links", "sources", "streams", "episodes", "items", "data"} {
						if sub, ok := m[nestedKey]; ok && !isZeroValue(sub) {
							if deep := findFirstMap(sub, depth+1); len(deep) > 0 {
								return deep
							}
						}
					}
					return m
				}
			}
		case map[string]any:
			for _, nestedKey := range []string{"server_data", "links", "sources", "streams", "episodes", "items", "data"} {
				if sub, ok := node[nestedKey]; ok && !isZeroValue(sub) {
					if deep := findFirstMap(sub, depth+1); len(deep) > 0 {
						return deep
					}
				}
			}
			for _, k := range orderedMapKeys(node) {
				if deep := findFirstMap(node[k], depth+1); len(deep) > 0 {
					return deep
				}
			}
			return node
		}
		return nil
	}

	for _, cand := range strings.Split(f.DetailEpisodesPath, ",") {
		p := strings.TrimSpace(cand)
		if p == "" {
			continue
		}
		if v, ok := GetByPath(root, p); ok && !isZeroValue(v) {
			if m := findFirstMap(v, 0); len(m) > 0 {
				return sortedMapKeys(m)
			}
		}
	}
	if movieMap != nil {
		for _, k := range []string{"episodes", "servers", "seasons", "links", "sources", "streams"} {
			if v, ok := movieMap[k]; ok && !isZeroValue(v) {
				if m := findFirstMap(v, 0); len(m) > 0 {
					return sortedMapKeys(m)
				}
			}
		}
	}
	return nil
}

func firstPath(m map[string]any, expr string) any {
	v, _ := GetByPath(m, expr)
	return v
}

func prefixServerName(sourceName, serverName string) string {
	if sourceName == "" {
		return serverName
	}
	if strings.HasPrefix(serverName, sourceName) {
		return serverName
	}
	return fmt.Sprintf("%s - %s", sourceName, serverName)
}
