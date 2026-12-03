package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"kv-scraper/internal/model"
)

// SyncManager fetches external sources JSON files (Forgejo, GitHub, or HTTPS) and applies them.
type SyncManager struct {
	mu         sync.RWMutex
	filePath   string
	cfg        model.SyncConfig
	eng        *ScraperEngine
	allowLocal bool
	client     *http.Client
}

func NewSyncManager(dataDir string, eng *ScraperEngine, allowLocal bool) (*SyncManager, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	m := &SyncManager{
		filePath:   filepath.Join(dataDir, "sync.json"),
		eng:        eng,
		allowLocal: allowLocal,
		client: &http.Client{
			Transport: eng.transport,
			Timeout:   20 * time.Second,
		},
	}
	if err := m.load(); err != nil {
		return nil, err
	}
	return m, nil
}

func (m *SyncManager) load() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	raw, err := os.ReadFile(m.filePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			m.cfg = model.SyncConfig{Mode: "replace"}
			return nil
		}
		return err
	}
	if strings.TrimSpace(string(raw)) == "" {
		m.cfg = model.SyncConfig{Mode: "replace"}
		return nil
	}
	var cfg model.SyncConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return err
	}
	if cfg.Mode != "merge" {
		cfg.Mode = "replace"
	}
	m.cfg = cfg
	return nil
}

func (m *SyncManager) saveLocked() error {
	data, err := json.MarshalIndent(m.cfg, "", "  ")
	if err != nil {
		return err
	}
	tmp := m.filePath + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, m.filePath)
}

func (m *SyncManager) Status() model.SyncStatus {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return statusFromConfig(m.cfg)
}

func statusFromConfig(cfg model.SyncConfig) model.SyncStatus {
	mode := cfg.Mode
	if mode != "merge" {
		mode = "replace"
	}
	return model.SyncStatus{
		URL:             cfg.URL,
		HasToken:        strings.TrimSpace(cfg.Token) != "",
		AutoSyncMinutes: cfg.AutoSyncMinutes,
		Mode:            mode,
		LastSyncAt:      cfg.LastSyncAt,
		LastSyncError:   cfg.LastSyncError,
		LastSyncCount:   cfg.LastSyncCount,
	}
}

type SyncUpdateInput struct {
	URL             string `json:"url"`
	Token           string `json:"token,omitempty"`
	ClearToken      bool   `json:"clearToken,omitempty"`
	AutoSyncMinutes int    `json:"autoSyncMinutes,omitempty"`
	Mode            string `json:"mode,omitempty"`
}

func (m *SyncManager) UpdateConfig(in SyncUpdateInput) (model.SyncStatus, error) {
	rawURL := strings.TrimSpace(in.URL)
	if rawURL != "" {
		primaryURL, forgejoAPIURL, _, err := NormalizeRemoteSourcesURL(rawURL)
		if err != nil {
			return model.SyncStatus{}, err
		}
		if err := ValidateTargetURL(primaryURL, m.allowLocal, m.eng.selfBaseURL); err != nil {
			return model.SyncStatus{}, err
		}
		if forgejoAPIURL != "" {
			if err := ValidateTargetURL(forgejoAPIURL, m.allowLocal, m.eng.selfBaseURL); err != nil {
				return model.SyncStatus{}, err
			}
		}
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	m.cfg.URL = rawURL
	if in.ClearToken {
		m.cfg.Token = ""
	} else if strings.TrimSpace(in.Token) != "" {
		m.cfg.Token = strings.TrimSpace(in.Token)
	}
	if in.AutoSyncMinutes >= 0 {
		m.cfg.AutoSyncMinutes = in.AutoSyncMinutes
	}
	if in.Mode == "merge" || in.Mode == "replace" {
		m.cfg.Mode = in.Mode
	} else if m.cfg.Mode == "" {
		m.cfg.Mode = "replace"
	}

	if err := m.saveLocked(); err != nil {
		return model.SyncStatus{}, err
	}
	return statusFromConfig(m.cfg), nil
}

// SeedDefaultIfEmpty seeds SOURCES_URL / SOURCES_TOKEN env vars only when no URL is saved yet.
func (m *SyncManager) SeedDefaultIfEmpty(ctx context.Context, rawURL, rawToken string) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return
	}
	m.mu.RLock()
	existing := m.cfg.URL
	m.mu.RUnlock()
	if strings.TrimSpace(existing) != "" {
		return
	}
	if _, err := m.UpdateConfig(SyncUpdateInput{URL: rawURL, Token: rawToken, Mode: "replace"}); err == nil {
		_, _, _ = m.FetchAndApply(ctx, "", "", "")
	}
}

func (m *SyncManager) StartAutoSync(ctx context.Context) {
	ticker := time.NewTicker(1 * time.Minute)
	go func() {
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				m.mu.RLock()
				mins := m.cfg.AutoSyncMinutes
				hasURL := strings.TrimSpace(m.cfg.URL) != ""
				last := m.cfg.LastSyncAt
				m.mu.RUnlock()
				if mins > 0 && hasURL && (last.IsZero() || time.Since(last) >= time.Duration(mins)*time.Minute) {
					_, _, _ = m.FetchAndApply(ctx, "", "", "")
				}
			}
		}
	}()
}

// FetchAndApply pulls remote JSON from overrideURL (or saved config), validates every source,
// and applies either replace or merge mode. Empty remote lists (`[]`) succeed without wiping sources.
func (m *SyncManager) FetchAndApply(ctx context.Context, overrideURL, overrideToken, mode string) (model.SyncStatus, int, error) {
	m.mu.RLock()
	targetURL := strings.TrimSpace(overrideURL)
	if targetURL == "" {
		targetURL = strings.TrimSpace(m.cfg.URL)
	}
	tok := strings.TrimSpace(overrideToken)
	if tok == "" {
		tok = strings.TrimSpace(m.cfg.Token)
	}
	effMode := strings.TrimSpace(mode)
	if effMode != "merge" && effMode != "replace" {
		effMode = m.cfg.Mode
	}
	if effMode != "merge" {
		effMode = "replace"
	}
	m.mu.RUnlock()

	if targetURL == "" {
		return m.Status(), 0, fmt.Errorf("sync url is not configured")
	}

	primaryURL, forgejoAPIURL, isGitHub, err := NormalizeRemoteSourcesURL(targetURL)
	if err != nil {
		return m.recordError(err), 0, err
	}

	list, err := m.fetchRemoteList(ctx, primaryURL, forgejoAPIURL, tok, isGitHub)
	if err != nil {
		return m.recordError(err), 0, err
	}

	for _, src := range list {
		if err := m.eng.ValidateSource(src); err != nil {
			vErr := fmt.Errorf("source %q failed validation: %w", src.Name, err)
			return m.recordError(vErr), 0, vErr
		}
	}

	// Safety guard: never wipe local sources if the remote file is empty (`[]`).
	appliedCount := 0
	if len(list) > 0 {
		var applied []model.SourceConfig
		if effMode == "merge" {
			applied, err = m.eng.Store().Import(list)
		} else {
			applied, err = m.eng.Store().ReplaceAll(list)
		}
		if err != nil {
			return m.recordError(err), 0, err
		}
		appliedCount = len(applied)
	}

	m.mu.Lock()
	m.cfg.LastSyncAt = time.Now().UTC()
	m.cfg.LastSyncError = ""
	m.cfg.LastSyncCount = appliedCount
	_ = m.saveLocked()
	st := statusFromConfig(m.cfg)
	m.mu.Unlock()

	return st, appliedCount, nil
}

func (m *SyncManager) recordError(err error) model.SyncStatus {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cfg.LastSyncAt = time.Now().UTC()
	m.cfg.LastSyncError = err.Error()
	_ = m.saveLocked()
	return statusFromConfig(m.cfg)
}

func (m *SyncManager) fetchRemoteList(ctx context.Context, primaryURL, forgejoAPIURL, tok string, isGitHub bool) ([]model.SourceConfig, error) {
	list, err := m.fetchSingleJSON(ctx, primaryURL, tok, isGitHub)
	if err == nil {
		return list, nil
	}
	if forgejoAPIURL != "" && forgejoAPIURL != primaryURL {
		if fallbackList, fbErr := m.fetchSingleJSON(ctx, forgejoAPIURL, tok, false); fbErr == nil {
			return fallbackList, nil
		}
	}
	return nil, err
}

func (m *SyncManager) fetchSingleJSON(ctx context.Context, targetURL, tok string, isGitHub bool) ([]model.SourceConfig, error) {
	if err := ValidateTargetURL(targetURL, m.allowLocal, m.eng.selfBaseURL); err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", defaultUserAgent)
	req.Header.Set("Accept", "application/json, text/plain, */*")

	if tok != "" {
		lower := strings.ToLower(tok)
		switch {
		case strings.HasPrefix(lower, "bearer ") || strings.HasPrefix(lower, "token "):
			req.Header.Set("Authorization", tok)
		case isGitHub:
			req.Header.Set("Authorization", "Bearer "+tok)
		default:
			req.Header.Set("Authorization", "token "+tok)
		}
	}

	resp, err := m.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("remote url returned status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return nil, err
	}
	return parseRemoteSourcesPayload(body)
}

func parseRemoteSourcesPayload(body []byte) ([]model.SourceConfig, error) {
	trimmed := strings.TrimSpace(string(body))
	if trimmed == "" {
		return nil, fmt.Errorf("remote response is empty")
	}
	if strings.HasPrefix(trimmed, "[") {
		var list []model.SourceConfig
		if err := json.Unmarshal([]byte(trimmed), &list); err != nil {
			return nil, fmt.Errorf("invalid sources array json: %w", err)
		}
		return list, nil
	}
	var wrapper struct {
		Sources []model.SourceConfig `json:"sources"`
	}
	if err := json.Unmarshal([]byte(trimmed), &wrapper); err == nil && wrapper.Sources != nil {
		return wrapper.Sources, nil
	}
	var single model.SourceConfig
	if err := json.Unmarshal([]byte(trimmed), &single); err != nil {
		return nil, fmt.Errorf("invalid source json: %w", err)
	}
	if single.Name == "" && single.BaseURL == "" {
		return nil, fmt.Errorf("remote json missing sources")
	}
	return []model.SourceConfig{single}, nil
}

// NormalizeRemoteSourcesURL expands shorthand GitHub or Forgejo/Gitea repository URLs
// into direct raw URLs plus a Forgejo API fallback URL for private repositories.
func NormalizeRemoteSourcesURL(raw string) (primaryURL string, forgejoAPIURL string, isGitHub bool, err error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", "", false, fmt.Errorf("url is empty")
	}

	// Support gh:owner/repo[@branch]
	if strings.HasPrefix(strings.ToLower(s), "gh:") {
		rest := strings.TrimSpace(s[3:])
		branch := "main"
		if at := strings.Index(rest, "@"); at > 0 {
			branch = strings.TrimSpace(rest[at+1:])
			rest = strings.TrimSpace(rest[:at])
		}
		parts := strings.Split(strings.Trim(rest, "/"), "/")
		if len(parts) < 2 {
			return "", "", true, fmt.Errorf("invalid github shorthand %q", raw)
		}
		filePath := "sources.json"
		if len(parts) > 2 {
			filePath = strings.Join(parts[2:], "/")
		}
		u := fmt.Sprintf("https://raw.githubusercontent.com/%s/%s/%s/%s", parts[0], parts[1], url.PathEscape(branch), filePath)
		return u, "", true, nil
	}

	if !strings.HasPrefix(s, "http://") && !strings.HasPrefix(s, "https://") {
		s = "https://" + s
	}

	parsed, err := url.Parse(s)
	if err != nil {
		return "", "", false, fmt.Errorf("invalid url: %w", err)
	}
	host := strings.ToLower(parsed.Hostname())
	origin := parsed.Scheme + "://" + parsed.Host
	trimmedPath := strings.Trim(parsed.Path, "/")
	parts := []string{}
	if trimmedPath != "" {
		parts = strings.Split(trimmedPath, "/")
	}

	// GitHub repository or blob/raw URL
	if host == "github.com" || host == "www.github.com" {
		if len(parts) >= 2 {
			owner, repo := parts[0], strings.TrimSuffix(parts[1], ".git")
			if len(parts) == 2 {
				return fmt.Sprintf("https://raw.githubusercontent.com/%s/%s/main/sources.json", owner, repo), "", true, nil
			}
			if len(parts) >= 5 && (parts[2] == "blob" || parts[2] == "raw") {
				return fmt.Sprintf("https://raw.githubusercontent.com/%s/%s/%s", owner, repo, strings.Join(parts[3:], "/")), "", true, nil
			}
		}
		return parsed.String(), "", true, nil
	}
	if host == "raw.githubusercontent.com" {
		return parsed.String(), "", true, nil
	}

	// Forgejo / Gitea API raw endpoint passed directly
	if strings.Contains(parsed.Path, "/api/v1/repos/") {
		return parsed.String(), "", false, nil
	}

	// Forgejo / Gitea HTML URL formats:
	// - /owner/repo
	// - /owner/repo/src/branch/<br>/<path>
	// - /owner/repo/raw/branch/<br>/<path>
	if len(parts) == 2 {
		owner, repo := parts[0], strings.TrimSuffix(parts[1], ".git")
		if !strings.HasSuffix(strings.ToLower(repo), ".json") {
			rawURL := fmt.Sprintf("%s/%s/%s/raw/branch/main/sources.json", origin, owner, repo)
			apiURL := fmt.Sprintf("%s/api/v1/repos/%s/%s/raw/sources.json?ref=main", origin, owner, repo)
			return rawURL, apiURL, false, nil
		}
	}
	if len(parts) >= 6 && (parts[2] == "src" || parts[2] == "raw") && parts[3] == "branch" {
		owner, repo := parts[0], parts[1]
		branch := parts[4]
		filePath := strings.Join(parts[5:], "/")
		rawURL := fmt.Sprintf("%s/%s/%s/raw/branch/%s/%s", origin, owner, repo, branch, filePath)
		apiURL := fmt.Sprintf("%s/api/v1/repos/%s/%s/raw/%s?ref=%s", origin, owner, repo, filePath, url.QueryEscape(branch))
		return rawURL, apiURL, false, nil
	}

	return parsed.String(), "", false, nil
}
