package setting

import (
	"fmt"
	"net/url"
	"strings"
)

// NormalizeAppLink permits empty or absolute HTTP(S) URLs without embedded credentials.
// These links are sent to clients, so invalid legacy values must not be emitted.
func NormalizeAppLink(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", nil
	}
	if len(value) > 2048 {
		return "", fmt.Errorf("URL is too long")
	}
	parsed, err := url.Parse(value)
	if err != nil || parsed == nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Hostname() == "" || parsed.User != nil || parsed.Opaque != "" {
		return "", fmt.Errorf("expected an absolute HTTP or HTTPS URL without credentials")
	}
	return value, nil
}
