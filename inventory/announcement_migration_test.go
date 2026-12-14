package inventory

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/cloudreve/Cloudreve/v4/ent/enttest"
	"github.com/cloudreve/Cloudreve/v4/pkg/logging"
	"github.com/stretchr/testify/require"
)

func TestInitializeAnnouncementSettingsOnExistingDatabase(t *testing.T) {
	ctx := context.Background()
	client := enttest.Open(t, "sqlite3", filepath.Join(t.TempDir(), "announcement.db"))
	t.Cleanup(func() { require.NoError(t, client.Close()) })
	require.NoError(t, client.Setting.Create().SetName(DBVersionPrefix+"4.0.0").SetValue("installed").Exec(ctx))
	require.NoError(t, client.Setting.Create().SetName("site_announcement").SetValue("keep me").Exec(ctx))
	logger := logging.NewConsoleLogger(logging.LevelError)

	_, err := InitializeDBClient(logger, client, nil, "4.0.0")
	require.NoError(t, err)
	settings := NewSettingClient(client, nil)
	value, err := settings.Get(ctx, "site_announcement")
	require.NoError(t, err)
	require.Equal(t, "keep me", value)
	value, err = settings.Get(ctx, "site_announcement_revision")
	require.NoError(t, err)
	require.Equal(t, "", value)
	value, err = settings.Get(ctx, "disable_sub_address_email")
	require.NoError(t, err)
	require.Equal(t, "0", value)
	for key, expected := range map[string]string{"email_domain_filter_mode": "0", "email_domain_filter_rules": "", "default_symbolics": "[]", "app_feedback": "", "app_forum": ""} {
		value, err = settings.Get(ctx, key)
		require.NoError(t, err)
		require.Equal(t, expected, value)
	}
	require.NoError(t, settings.Set(ctx, map[string]string{"disable_sub_address_email": "1", "app_feedback": "https://example.com/help"}))
	_, err = InitializeDBClient(logger, client, nil, "4.0.0")
	require.NoError(t, err)
	value, err = settings.Get(ctx, "disable_sub_address_email")
	require.NoError(t, err)
	require.Equal(t, "1", value)
	value, err = settings.Get(ctx, "app_feedback")
	require.NoError(t, err)
	require.Equal(t, "https://example.com/help", value)
}
