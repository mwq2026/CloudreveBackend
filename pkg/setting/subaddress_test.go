package setting

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDisableSubAddressEmailSetting(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		value any
		want  bool
	}{
		{nil, false}, {"0", false}, {"1", true},
	} {
		store := &staticSettingStore{settings: map[string]any{}}
		if tc.value != nil {
			store.settings["disable_sub_address_email"] = tc.value
		}
		require.Equal(t, tc.want, NewProvider(store).DisableSubAddressEmail(ctx))
	}
}
