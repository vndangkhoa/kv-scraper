package engine

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"kv-scraper/internal/model"
)

var slugSanitizeRe = regexp.MustCompile(`[^a-z0-9-]+`)

// Store persists user-injected SourceConfigs cleanly as sources.json.
type Store struct {
	mu       sync.RWMutex
	filePath string
	sources  []model.SourceConfig
}

func NewStore(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	s := &Store{
		filePath: filepath.Join(dataDir, "sources.json"),
	}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) load() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	raw, err := os.ReadFile(s.filePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			s.sources = []model.SourceConfig{}
			return nil
		}
		return fmt.Errorf("read sources file: %w", err)
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		s.sources = []model.SourceConfig{}
		return nil
	}

	var list []model.SourceConfig
	if err := json.Unmarshal(raw, &list); err != nil {
		return fmt.Errorf("parse sources file: %w", err)
	}
	s.sources = list
	return nil
}

func (s *Store) saveLocked() error {
	data, err := json.MarshalIndent(s.sources, "", "  ")
	if err != nil {
		return err
	}
	tmpPath := s.filePath + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmpPath, s.filePath)
}

func (s *Store) List() []model.SourceConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]model.SourceConfig, len(s.sources))
	copy(out, s.sources)
	return out
}

func (s *Store) Enabled() []model.SourceConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var out []model.SourceConfig
	for _, src := range s.sources {
		if src.Enabled {
			out = append(out, src)
		}
	}
	return out
}

func (s *Store) Get(id string) (model.SourceConfig, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, src := range s.sources {
		if src.ID == id {
			return src, true
		}
	}
	return model.SourceConfig{}, false
}

func (s *Store) Upsert(src model.SourceConfig) (model.SourceConfig, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	src = normalizeSourceConfig(src)
	if src.ID == "" {
		src.ID = generateSourceID(src.Name)
	}
	src.UpdatedAt = time.Now().UTC()

	for i := range s.sources {
		if s.sources[i].ID == src.ID {
			s.sources[i] = src
			if err := s.saveLocked(); err != nil {
				return model.SourceConfig{}, err
			}
			return src, nil
		}
	}

	s.sources = append(s.sources, src)
	if err := s.saveLocked(); err != nil {
		return model.SourceConfig{}, err
	}
	return src, nil
}

func (s *Store) Import(items []model.SourceConfig) ([]model.SourceConfig, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var imported []model.SourceConfig
	for _, raw := range items {
		src := normalizeSourceConfig(raw)
		if src.ID == "" {
			src.ID = generateSourceID(src.Name)
		}
		src.UpdatedAt = time.Now().UTC()

		replaced := false
		for i := range s.sources {
			if s.sources[i].ID == src.ID {
				s.sources[i] = src
				replaced = true
				break
			}
		}
		if !replaced {
			s.sources = append(s.sources, src)
		}
		imported = append(imported, src)
	}
	if err := s.saveLocked(); err != nil {
		return nil, err
	}
	return imported, nil
}

func (s *Store) ReplaceAll(items []model.SourceConfig) ([]model.SourceConfig, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	seen := make(map[string]bool)
	next := make([]model.SourceConfig, 0, len(items))
	for _, raw := range items {
		src := normalizeSourceConfig(raw)
		if src.ID == "" {
			src.ID = generateSourceID(src.Name)
		}
		if seen[src.ID] {
			continue
		}
		seen[src.ID] = true
		src.UpdatedAt = time.Now().UTC()
		next = append(next, src)
	}
	s.sources = next
	if err := s.saveLocked(); err != nil {
		return nil, err
	}
	out := make([]model.SourceConfig, len(next))
	copy(out, next)
	return out, nil
}

func (s *Store) SetEnabled(id string, enabled bool) (model.SourceConfig, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i := range s.sources {
		if s.sources[i].ID == id {
			s.sources[i].Enabled = enabled
			s.sources[i].UpdatedAt = time.Now().UTC()
			if err := s.saveLocked(); err != nil {
				return model.SourceConfig{}, err
			}
			return s.sources[i], nil
		}
	}
	return model.SourceConfig{}, fmt.Errorf("source %q not found", id)
}

func (s *Store) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	idx := -1
	for i := range s.sources {
		if s.sources[i].ID == id {
			idx = i
			break
		}
	}
	if idx == -1 {
		return fmt.Errorf("source %q not found", id)
	}
	s.sources = append(s.sources[:idx], s.sources[idx+1:]...)
	return s.saveLocked()
}

func normalizeSourceConfig(src model.SourceConfig) model.SourceConfig {
	src.ID = strings.TrimSpace(src.ID)
	src.Name = strings.TrimSpace(src.Name)
	if src.Name == "" {
		src.Name = src.ID
	}
	src.BaseURL = strings.TrimRight(strings.TrimSpace(src.BaseURL), "/")
	src.ImageBaseURL = strings.TrimRight(strings.TrimSpace(src.ImageBaseURL), "/")

	var cleanMirrors []string
	for _, m := range src.Mirrors {
		m = strings.TrimRight(strings.TrimSpace(m), "/")
		if m != "" && m != src.BaseURL {
			cleanMirrors = append(cleanMirrors, m)
		}
	}
	src.Mirrors = cleanMirrors

	if src.TimeoutSeconds <= 0 {
		src.TimeoutSeconds = 15
	}
	return src
}

func generateSourceID(name string) string {
	slug := strings.ToLower(foldVietnamese(strings.TrimSpace(name)))
	slug = slugSanitizeRe.ReplaceAllString(slug, "-")
	slug = strings.Trim(slug, "-")
	if slug == "" {
		return fmt.Sprintf("source-%d", time.Now().Unix())
	}
	return slug
}
