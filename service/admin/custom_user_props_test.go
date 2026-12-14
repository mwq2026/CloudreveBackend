package admin

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/cloudreve/Cloudreve/v4/application/dependency"
	"github.com/cloudreve/Cloudreve/v4/ent"
	"github.com/cloudreve/Cloudreve/v4/ent/enttest"
	"github.com/cloudreve/Cloudreve/v4/inventory"
	"github.com/cloudreve/Cloudreve/v4/pkg/cache"
	"github.com/cloudreve/Cloudreve/v4/pkg/hashid"
	"github.com/cloudreve/Cloudreve/v4/pkg/logging"
	"github.com/cloudreve/Cloudreve/v4/pkg/util"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type defaultUserClient struct{ inventory.UserClient }

func (defaultUserClient) GetByID(_ context.Context, id int) (*ent.User, error) {
	if id == 1 {
		return &ent.User{ID: id}, nil
	}
	return nil, errors.New("not found")
}

func TestCustomUserPropertyDefaultSetting(t *testing.T) {
	ctx := context.Background()
	db := enttest.Open(t, "sqlite3", filepath.Join(t.TempDir(), "settings.db"))
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	require.NoError(t, db.Setting.Create().SetName("custom_props").SetValue("[]").Exec(ctx))
	kv := cache.NewMemoStore("", logging.NewConsoleLogger(logging.LevelError))
	store := inventory.NewSettingClient(db, kv)
	enc, err := hashid.New("test")
	require.NoError(t, err)
	dep := dependency.NewDependency(dependency.WithSettingClient(store), dependency.WithKV(kv), dependency.WithUserClient(defaultUserClient{}), dependency.WithHashIDEncoder(enc))
	c, engine := gin.CreateTestContext(httptest.NewRecorder())
	engine.ContextWithFallback = true
	c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
	util.WithValue(c, dependency.DepCtx{}, dep)
	jsonFor := func(id string) string { return fmt.Sprintf(`[{"id":"assigned","type":"user","default":%q}]`, id) }
	valid := jsonFor(hashid.EncodeUserID(enc, 1))
	_, err = (&SetSettingService{Settings: map[string]string{"custom_props": valid}}).SetSetting(c)
	require.NoError(t, err)
	for _, bad := range []string{jsonFor(hashid.EncodeUserID(enc, 2)), jsonFor(hashid.EncodeFileID(enc, 1)), "not json"} {
		_, err = (&SetSettingService{Settings: map[string]string{"custom_props": bad}}).SetSetting(c)
		require.Error(t, err)
		stored, err := store.Gets(ctx, []string{"custom_props"})
		require.NoError(t, err)
		require.Equal(t, valid, stored["custom_props"])
	}
	_, err = (&SetSettingService{Settings: map[string]string{"custom_props": jsonFor("")}}).SetSetting(c)
	require.NoError(t, err)
}
