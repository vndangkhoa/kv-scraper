package engine

import (
	"fmt"
	"net"
	"net/url"
	"strings"
)

// ValidateTargetURL checks that rawURL is http/https and does not target private/loopback IPs
// unless allowLocal is true or it targets this service's own built-in /demo/ routes.
func ValidateTargetURL(rawURL string, allowLocal bool, selfBaseURL string) error {
	if strings.TrimSpace(rawURL) == "" {
		return fmt.Errorf("url is empty")
	}

	parsed, err := url.Parse(rawURL)
	if err != nil {
		return fmt.Errorf("invalid url: %w", err)
	}

	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return fmt.Errorf("unsupported url scheme %q", parsed.Scheme)
	}

	host := strings.ToLower(parsed.Hostname())
	if host == "" {
		return fmt.Errorf("url missing host")
	}

	if allowLocal {
		return nil
	}

	if isSelfDemoURL(parsed, selfBaseURL) {
		return nil
	}

	if host == "localhost" || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
		return fmt.Errorf("local host %q is blocked", host)
	}

	if ip := net.ParseIP(host); ip != nil {
		if isBlockedIP(ip) {
			return fmt.Errorf("private or loopback ip %q is blocked", host)
		}
		return nil
	}

	ips, err := net.LookupIP(host)
	if err == nil {
		for _, ip := range ips {
			if isBlockedIP(ip) {
				return fmt.Errorf("host %q resolves to blocked ip %s", host, ip.String())
			}
		}
	}

	return nil
}

func isSelfDemoURL(parsed *url.URL, selfBaseURL string) bool {
	if parsed == nil || selfBaseURL == "" {
		return false
	}
	selfParsed, err := url.Parse(selfBaseURL)
	if err != nil {
		return false
	}
	return strings.EqualFold(parsed.Host, selfParsed.Host) && strings.HasPrefix(parsed.Path, "/demo/")
}

func isBlockedIP(ip net.IP) bool {
	return ip.IsLoopback() ||
		ip.IsPrivate() ||
		ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() ||
		ip.IsMulticast() ||
		ip.IsUnspecified()
}
