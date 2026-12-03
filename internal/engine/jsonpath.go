package engine

import (
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

var (
	htmlTagRe    = regexp.MustCompile(`<[^>]*>`)
	tagCleanRe   = regexp.MustCompile(`(?i)\b(thuyet\s*minh|vietsub|long\s*tieng|full|hd|cam|raw|20\d\d|19\d\d)\b|[\(\[\{].*?[\)\]\}]`)
	nonAlnumRe   = regexp.MustCompile(`[^a-z0-9]+`)
	epNumberRe   = regexp.MustCompile(`(\d+)`)
	multiSpaceRe = regexp.MustCompile(`\s+`)
)

// GetByPath evaluates comma-separated candidate dot paths against root JSON data.
func GetByPath(root any, expr string) (any, bool) {
	if root == nil || strings.TrimSpace(expr) == "" {
		return nil, false
	}
	for _, candidate := range strings.Split(expr, ",") {
		path := strings.TrimSpace(candidate)
		if path == "" {
			continue
		}
		if path == "." {
			return root, true
		}
		if val, ok := walkDotPath(root, path); ok && !isZeroValue(val) {
			return val, true
		}
	}
	return nil, false
}

func walkDotPath(cur any, path string) (any, bool) {
	parts := strings.Split(path, ".")
	for _, part := range parts {
		if cur == nil {
			return nil, false
		}
		switch node := cur.(type) {
		case map[string]any:
			next, ok := node[part]
			if !ok {
				return nil, false
			}
			cur = next
		case []any:
			idx, err := strconv.Atoi(part)
			if err != nil || idx < 0 || idx >= len(node) {
				return nil, false
			}
			cur = node[idx]
		default:
			return nil, false
		}
	}
	return cur, true
}

func isZeroValue(v any) bool {
	if v == nil {
		return true
	}
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x) == ""
	case []any:
		return len(x) == 0
	case map[string]any:
		return len(x) == 0
	}
	return false
}

// CoerceString extracts a readable string from arbitrary JSON scalar, object, or slice values.
func CoerceString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(x)
	case float64:
		if x == float64(int64(x)) {
			return strconv.FormatInt(int64(x), 10)
		}
		return strconv.FormatFloat(x, 'f', -1, 64)
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	case bool:
		if x {
			return "true"
		}
		return "false"
	case map[string]any:
		for _, key := range []string{"m3u8", "hls", "stream_url", "url", "src", "file", "link", "name", "title", "id", "slug"} {
			if sub, ok := x[key]; ok {
				if s := CoerceString(sub); s != "" {
					return s
				}
			}
		}
		return ""
	case []any:
		parts := CoerceStringSlice(x)
		return strings.Join(parts, ", ")
	default:
		return strings.TrimSpace(fmt.Sprintf("%v", v))
	}
}

// CoerceStringSlice normalizes string arrays, [{name:...}] arrays, or comma-separated strings.
func CoerceStringSlice(v any) []string {
	switch x := v.(type) {
	case nil:
		return nil
	case []string:
		var out []string
		for _, item := range x {
			if s := strings.TrimSpace(item); s != "" {
				out = append(out, s)
			}
		}
		return out
	case []any:
		var out []string
		for _, item := range x {
			if s := CoerceString(item); s != "" {
				out = append(out, s)
			}
		}
		return out
	case string:
		var out []string
		for _, part := range strings.Split(x, ",") {
			if s := strings.TrimSpace(part); s != "" {
				out = append(out, s)
			}
		}
		return out
	default:
		if s := CoerceString(v); s != "" {
			return []string{s}
		}
		return nil
	}
}

// CoerceInt parses ints cleanly from numbers or strings like "2025".
func CoerceInt(v any) int {
	switch x := v.(type) {
	case int:
		return x
	case int64:
		return int(x)
	case float64:
		return int(x)
	case string:
		x = strings.TrimSpace(x)
		if x == "" {
			return 0
		}
		if n, err := strconv.Atoi(x); err == nil {
			return n
		}
		if f, err := strconv.ParseFloat(x, 64); err == nil {
			return int(f)
		}
		if m := epNumberRe.FindString(x); m != "" {
			if n, err := strconv.Atoi(m); err == nil {
				return n
			}
		}
		return 0
	default:
		return 0
	}
}

// StripHTML cleans HTML markup from plot descriptions.
func StripHTML(s string) string {
	if s == "" {
		return ""
	}
	clean := htmlTagRe.ReplaceAllString(s, " ")
	clean = html.UnescapeString(clean)
	clean = multiSpaceRe.ReplaceAllString(clean, " ")
	return strings.TrimSpace(clean)
}

// ResolveMediaURL turns relative image paths into full URLs using imageBase or baseURL.
func ResolveMediaURL(raw, imageBase, baseURL string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://") {
		return raw
	}
	if strings.HasPrefix(raw, "//") {
		return "https:" + raw
	}

	prefix := strings.TrimRight(strings.TrimSpace(imageBase), "/")
	if prefix == "" && strings.TrimSpace(baseURL) != "" {
		if u, err := url.Parse(baseURL); err == nil {
			prefix = u.Scheme + "://" + u.Host
		}
	}
	if prefix == "" {
		return raw
	}
	if strings.HasPrefix(raw, "/") {
		return prefix + raw
	}
	return prefix + "/" + raw
}

// ParseEpisodeNumber extracts a numeric episode index or falls back to seqIdx.
func ParseEpisodeNumber(name string, seqIdx int) int {
	if m := epNumberRe.FindStringSubmatch(name); len(m) > 1 {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
			return n
		}
	}
	return seqIdx + 1
}

// NormalizeKey folds diacritics and non-alphanumeric characters for cross-source title matching.
func NormalizeKey(s string) string {
	if s == "" {
		return ""
	}
	s = strings.ToLower(s)
	s = foldVietnamese(s)
	s = tagCleanRe.ReplaceAllString(s, "")
	return nonAlnumRe.ReplaceAllString(s, "")
}

func foldVietnamese(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r == 'đ':
			b.WriteByte('d')
		case strings.ContainsRune("àáảãạăằắẳẵặâầấẩẫậ", r):
			b.WriteByte('a')
		case strings.ContainsRune("èéẻẽẹêềếểễệ", r):
			b.WriteByte('e')
		case strings.ContainsRune("ìíỉĩị", r):
			b.WriteByte('i')
		case strings.ContainsRune("òóỏõọôồốổỗộơờớởỡợ", r):
			b.WriteByte('o')
		case strings.ContainsRune("ùúủũụưừứửữự", r):
			b.WriteByte('u')
		case strings.ContainsRune("ỳýỷỹỵ", r):
			b.WriteByte('y')
		case unicode.Is(unicode.Mn, r):
			continue
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}
