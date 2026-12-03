package engine

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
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
		"category": "action",
		"country":  "us",
		"slug":     "sample",
		"query":    "sample",
		"page":     "1",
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
		// Cross-source fallback when another enabled source uses a different slug for the same title.
		var fbWg sync.WaitGroup
		for i, src := range sources {
			if direct[i] != nil {
				continue
			}
			fbWg.Add(1)
			go func(idx int, sc model.SourceConfig) {
				defer fbWg.Done()
				matched := e.findMatchingDetailInSource(ctx, sc, primary)
				if matched != nil {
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
		detail, detailURL, err := e.fetchSourceDetail(ctx, src, items[0].Slug)
		report.DetailURL = detailURL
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
	tmpl := strings.TrimSpace(src.Endpoints.DetailURL)
	if tmpl == "" {
		return nil, "", fmt.Errorf("source %q has no detailUrl template", src.Name)
	}
	root, usedURL, err := e.fetchJSONWithMirrors(ctx, src, tmpl, map[string]string{
		"slug": slug,
	})
	if err != nil {
		return nil, usedURL, err
	}
	movie := parseMovieDetail(src, slug, root)
	if movie == nil {
		return nil, usedURL, fmt.Errorf("movie not found in response")
	}
	return movie, usedURL, nil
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

func parseMovieDetail(src model.SourceConfig, fallbackSlug string, root any) *model.RophimMovie {
	f := src.Fields.WithDefaults()
	imgBase := resolveImageBase(src, root, f)

	var movieMap map[string]any
	if val, ok := GetByPath(root, f.DetailMoviePath); ok {
		if m, ok := val.(map[string]any); ok {
			movieMap = m
		}
	}
	if movieMap == nil {
		if m, ok := root.(map[string]any); ok {
			if _, hasTitle := GetByPath(m, f.Title); hasTitle {
				movieMap = m
			} else if _, hasSlug := GetByPath(m, f.Slug); hasSlug {
				movieMap = m
			}
		}
	}
	if movieMap == nil {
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

	var epRaw any
	if v, ok := GetByPath(root, f.DetailEpisodesPath); ok {
		epRaw = v
	} else if v, ok := GetByPath(movieMap, "episodes"); ok {
		epRaw = v
	}
	movie.Episodes = parseEpisodes(src, f, epRaw)

	return &movie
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

func parseEpisodes(src model.SourceConfig, f model.FieldMapping, raw any) []model.Episode {
	arr, ok := raw.([]any)
	if !ok || len(arr) == 0 {
		return nil
	}

	var out []model.Episode
	for _, entry := range arr {
		m, ok := entry.(map[string]any)
		if !ok {
			continue
		}

		// Grouped format: [{ server_name: "...", server_data: [...] }]
		if srvItemsRaw, hasSrvItems := GetByPath(m, f.ServerItems); hasSrvItems {
			srvItems, ok := srvItemsRaw.([]any)
			if ok {
				srvName := CoerceString(firstPath(m, f.ServerName))
				if srvName == "" {
					srvName = "Server"
				}
				fullServerName := prefixServerName(src.Name, srvName)
				for idx, epEntry := range srvItems {
					epMap, ok := epEntry.(map[string]any)
					if !ok {
						continue
					}
					if ep, valid := mapSingleEpisode(f, fullServerName, idx, epMap); valid {
						out = append(out, ep)
					}
				}
				continue
			}
		}

		// Flat format: [{ number: 1, title: "...", url: "...", serverName: "..." }]
		srvName := CoerceString(firstPath(m, f.ServerName))
		if srvName == "" {
			srvName = "Default"
		}
		if ep, valid := mapSingleEpisode(f, prefixServerName(src.Name, srvName), len(out), m); valid {
			out = append(out, ep)
		}
	}
	return out
}

func mapSingleEpisode(f model.FieldMapping, serverName string, idx int, m map[string]any) (model.Episode, bool) {
	name := CoerceString(firstPath(m, f.EpisodeName))
	if name == "" {
		name = fmt.Sprintf("Tập %d", idx+1)
	}
	streamURL := CoerceString(firstPath(m, f.EpisodeStream))
	embedURL := CoerceString(firstPath(m, f.EpisodeEmbed))
	if streamURL == "" {
		streamURL = embedURL
	}
	if streamURL == "" && embedURL == "" {
		return model.Episode{}, false
	}

	num := CoerceInt(m["number"])
	if num <= 0 {
		num = ParseEpisodeNumber(name, idx)
	}

	var subs []model.SubtitleTrack
	if subRaw, ok := GetByPath(m, f.EpisodeSubtitles); ok {
		if subArr, ok := subRaw.([]any); ok {
			for _, sEntry := range subArr {
				sMap, ok := sEntry.(map[string]any)
				if !ok {
					continue
				}
				sURL := CoerceString(sMap["url"])
				if sURL == "" {
					sURL = CoerceString(sMap["src"])
				}
				if sURL == "" {
					continue
				}
				def, _ := sMap["default"].(bool)
				subs = append(subs, model.SubtitleTrack{
					Label:   CoerceString(sMap["label"]),
					Lang:    CoerceString(sMap["lang"]),
					URL:     sURL,
					Default: def,
				})
			}
		}
	}

	return model.Episode{
		Number:     num,
		Title:      name,
		URL:        streamURL,
		ServerName: serverName,
		EmbedURL:   embedURL,
		Subtitles:  subs,
	}, true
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
