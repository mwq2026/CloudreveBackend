package setting

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseDefaultSymbolics(t *testing.T) {
	ids, err := ParseDefaultSymbolics("[3, 1, 3, 2]")
	require.NoError(t, err)
	require.Equal(t, []int{3, 1, 2}, ids)

	ids, err = ParseDefaultSymbolics("[]")
	require.NoError(t, err)
	require.Empty(t, ids)

	ids, err = ParseDefaultSymbolics("")
	require.NoError(t, err)
	require.Empty(t, ids)

	for _, bad := range []string{"[0]", "[-1]", `["1"]`, "not-json", "{}"} {
		_, err = ParseDefaultSymbolics(bad)
		require.Error(t, err, bad)
	}
}

func TestDefaultSymbolicsProvider(t *testing.T) {
	provider := NewProvider(&staticSettingStore{settings: map[string]any{}})
	require.Empty(t, provider.DefaultSymbolics(context.Background()))

	provider = NewProvider(&staticSettingStore{settings: map[string]any{"default_symbolics": "[5, 2, 5]"}})
	require.Equal(t, []int{5, 2}, provider.DefaultSymbolics(context.Background()))

	provider = NewProvider(&staticSettingStore{settings: map[string]any{"default_symbolics": "invalid"}})
	require.Empty(t, provider.DefaultSymbolics(context.Background()))
}