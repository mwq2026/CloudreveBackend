package inventory

import (
	"context"
	"errors"
	"testing"

	"github.com/cloudreve/Cloudreve/v4/ent"
	"github.com/cloudreve/Cloudreve/v4/pkg/hashid"
	"github.com/stretchr/testify/require"
)

type referenceUsers struct {
	UserClient
	ids   map[int]bool
	calls int
}

func (u *referenceUsers) GetByID(_ context.Context, id int) (*ent.User, error) {
	u.calls++
	if u.ids[id] {
		return &ent.User{ID: id}, nil
	}
	return nil, errors.New("not found")
}

func TestValidateUserReference(t *testing.T) {
	enc, err := hashid.New("test-salt")
	require.NoError(t, err)
	users := &referenceUsers{ids: map[int]bool{1: true, 2: true}}
	cases := []struct {
		name, raw string
		valid     bool
	}{
		{"empty", "", true},
		{"active", hashid.EncodeUserID(enc, 1), true},
		{"inactive still exists", hashid.EncodeUserID(enc, 2), true},
		{"deleted", hashid.EncodeUserID(enc, 3), false},
		{"anonymous", hashid.EncodeUserID(enc, 0), false},
		{"wrong kind", hashid.EncodeFileID(enc, 1), false},
		{"invalid", "not-an-id", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateUserReference(context.Background(), enc, users, tc.raw)
			if tc.valid {
				require.NoError(t, err)
			} else {
				require.Error(t, err)
			}
		})
	}
	require.NoError(t, ValidateUserReference(context.Background(), nil, nil, ""))
	require.Error(t, ValidateUserReference(context.Background(), nil, users, hashid.EncodeUserID(enc, 1)))
	require.Error(t, ValidateUserReference(context.Background(), enc, nil, hashid.EncodeUserID(enc, 1)))
}
