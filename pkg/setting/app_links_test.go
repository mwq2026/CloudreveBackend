package setting

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNormalizeAppLink(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{"", ""}, {"  \t", ""}, {" https://example.com/help?a=1#top ", "https://example.com/help?a=1#top"},
		{"http://localhost:8080/forum", "http://localhost:8080/forum"},
	} {
		got, err := NormalizeAppLink(tc.input)
		require.NoError(t, err, tc.input)
		require.Equal(t, tc.want, got)
	}
	for _, input := range []string{"javascript:alert(1)", "data:text/html,hello", "//example.com", "https:///missing", "https://user:secret@example.com", "https://host name/", "https://example.com/\nattack", "https://example.com/" + strings.Repeat("a", 2048)} {
		_, err := NormalizeAppLink(input)
		require.Error(t, err, input)
	}
}

func TestAppLinksProvider(t *testing.T) {
	ctx := context.Background()
	p := NewProvider(&staticSettingStore{settings: map[string]any{"app_feedback": " https://example.com/help ", "app_forum": "javascript:alert(1)", "show_app_promotion": "1"}})
	app := p.AppSetting(ctx)
	require.Equal(t, "https://example.com/help", app.FeedbackLink)
	require.Empty(t, app.ForumLink)
	require.True(t, app.Promotion)
	app = NewProvider(&staticSettingStore{}).AppSetting(ctx)
	require.Empty(t, app.FeedbackLink)
	require.Empty(t, app.ForumLink)
}
