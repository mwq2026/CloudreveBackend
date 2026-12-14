package setting

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestEmailDomainFilter(t *testing.T) {
	tests := []struct {
		name, mode, rules, address string
		want                       bool
	}{
		{"disabled ignores rules", "0", "bad/path", "test@example.com", true},
		{"allowlist case and spaces", "1", "  EXAMPLE.COM , other.org ", "me@example.com", true},
		{"allowlist other", "1", "example.com", "me@other.org", false},
		{"exact match not subdomain", "1", "example.com", "me@sub.example.com", false},
		{"blocklist match", "2", "example.com", "me@EXAMPLE.COM", false},
		{"blocklist other", "2", "example.com", "me@other.org", true},
		{"empty allowlist", "1", "", "me@example.com", false},
		{"empty blocklist", "2", "", "me@example.com", true},
		{"unicode rule matches IDNA", "1", "例子.中国", "me@xn--fsqu00a.xn--fiqs8s", true},
		{"trailing dot", "1", "example.com.", "me@example.com", true},
		{"invalid mode fails closed", "bad", "example.com", "me@example.com", false},
		{"invalid rule fails closed", "2", "bad/path", "me@example.com", false},
		{"invalid email fails closed", "2", "example.com", "not-an-email", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, (EmailDomainFilter{Mode: tt.mode, Rules: tt.rules}).Allows(tt.address))
		})
	}
}

func TestParseEmailDomainRules(t *testing.T) {
	for _, input := range []string{"example.com", "例子.中国, EXAMPLE.com", " , "} {
		_, err := ParseEmailDomainRules(input)
		require.NoError(t, err, input)
	}
	for _, input := range []string{"localhost", "gmail", "*.example.com", "-invalid.com", "foo..com", "example.com/path", "foo@example.com", strings.Repeat("x", 64) + ".com"} {
		_, err := ParseEmailDomainRules(input)
		require.Error(t, err, input)
	}
}

func TestEmailDomainFilterProvider(t *testing.T) {
	provider := NewProvider(&staticSettingStore{settings: map[string]any{}})
	require.Equal(t, EmailDomainFilter{Mode: "0", Rules: ""}, provider.EmailDomainFilter(context.Background()))
	provider = NewProvider(&staticSettingStore{settings: map[string]any{"email_domain_filter_mode": "1", "email_domain_filter_rules": "example.com"}})
	require.True(t, provider.EmailDomainFilter(context.Background()).Allows("a@EXAMPLE.com"))
}
