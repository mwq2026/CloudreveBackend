package setting

import (
	"fmt"
	"strings"

	"golang.org/x/net/idna"
)

const (
	EmailDomainFilterDisabled  = "0"
	EmailDomainFilterAllowlist = "1"
	EmailDomainFilterBlocklist = "2"
)

type EmailDomainFilter struct {
	Mode  string
	Rules string
}

func ValidEmailDomainFilterMode(mode string) bool {
	return mode == EmailDomainFilterDisabled || mode == EmailDomainFilterAllowlist || mode == EmailDomainFilterBlocklist
}

// Normalize domain names with IDNA so Unicode and punycode forms compare equally.
// Rules are exact hostnames, not suffixes or wildcard patterns.
func normalizeEmailDomain(domain string) (string, error) {
	domain = strings.TrimSpace(domain)
	domain = strings.TrimSuffix(domain, ".")
	ascii, err := idna.Lookup.ToASCII(domain)
	if err != nil || ascii == "" || len(ascii) > 253 || !strings.Contains(ascii, ".") {
		return "", fmt.Errorf("invalid email domain %q", domain)
	}
	ascii = strings.ToLower(ascii)
	for _, label := range strings.Split(ascii, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return "", fmt.Errorf("invalid email domain %q", domain)
		}
		for _, c := range label {
			if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
				return "", fmt.Errorf("invalid email domain %q", domain)
			}
		}
	}
	return ascii, nil
}

func ParseEmailDomainRules(rules string) (map[string]struct{}, error) {
	result := make(map[string]struct{})
	for _, item := range strings.Split(rules, ",") {
		if strings.TrimSpace(item) == "" {
			continue
		}
		domain, err := normalizeEmailDomain(item)
		if err != nil {
			return nil, err
		}
		result[domain] = struct{}{}
	}
	return result, nil
}

// Allows only checks standard email registration; SSO follows its own flow.
// Invalid persisted policy fails closed when the filter is active.
func (f EmailDomainFilter) Allows(address string) bool {
	if f.Mode == EmailDomainFilterDisabled {
		return true
	}
	if !ValidEmailDomainFilterMode(f.Mode) {
		return false
	}
	rules, err := ParseEmailDomainRules(f.Rules)
	if err != nil {
		return false
	}
	at := strings.LastIndexByte(address, '@')
	if at <= 0 || at == len(address)-1 {
		return false
	}
	domain, err := normalizeEmailDomain(address[at+1:])
	if err != nil {
		return false
	}
	_, matches := rules[domain]
	if f.Mode == EmailDomainFilterAllowlist {
		return matches
	}
	return !matches
}
