package manager

import (
	"context"
	"errors"
	"testing"

	"github.com/cloudreve/Cloudreve/v4/application/dependency"
	"github.com/cloudreve/Cloudreve/v4/ent"
	"github.com/cloudreve/Cloudreve/v4/inventory"
	"github.com/cloudreve/Cloudreve/v4/inventory/types"
	"github.com/cloudreve/Cloudreve/v4/pkg/filemanager/fs"
	"github.com/cloudreve/Cloudreve/v4/pkg/hashid"
	"github.com/cloudreve/Cloudreve/v4/pkg/setting"
	"github.com/stretchr/testify/require"
)

type customUserSettings struct{ setting.Provider }

func (customUserSettings) CustomProps(context.Context) []types.CustomProps {
	return []types.CustomProps{{ID: "assignee", Type: types.CustomPropsTypeUser}}
}

type customUserClient struct{ inventory.UserClient }

func (customUserClient) GetByID(_ context.Context, id int) (*ent.User, error) {
	if id == 1 {
		return &ent.User{ID: id}, nil
	}
	return nil, errors.New("not found")
}

func TestUserCustomPropertyMetadata(t *testing.T) {
	enc, err := hashid.New("test")
	require.NoError(t, err)
	m := &manager{settings: customUserSettings{}, hasher: enc, dep: dependency.NewDependency(dependency.WithUserClient(customUserClient{}))}
	cases := []struct {
		name, value   string
		remove, valid bool
	}{
		{"existing", hashid.EncodeUserID(enc, 1), false, true},
		{"empty", "", false, true},
		{"missing", hashid.EncodeUserID(enc, 2), false, false},
		{"wrong type", hashid.EncodeFileID(enc, 1), false, false},
		{"invalid", "bad", false, false},
		{"remove ignores value", "bad", true, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, err := m.validateMetadata(context.Background(), fs.MetadataPatch{Key: "props:assignee", Value: tc.value, Remove: tc.remove})
			if tc.valid {
				require.NoError(t, err)
				require.Len(t, out, 1)
				require.True(t, out[0].UpdateModifiedAt)
			} else {
				require.Error(t, err)
			}
		})
	}
}
