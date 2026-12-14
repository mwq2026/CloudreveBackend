package basic

import (
	"github.com/cloudreve/Cloudreve/v4/ent"
	"github.com/cloudreve/Cloudreve/v4/inventory/types"
	"github.com/cloudreve/Cloudreve/v4/pkg/setting"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestPendingAnnouncement(t *testing.T) {
	site := &setting.SiteBasic{Announcement: "Hello", AnnouncementRevision: "revision-1"}
	require.Nil(t, pendingAnnouncement(site, nil))
	require.Nil(t, pendingAnnouncement(site, &ent.User{}))
	u := &ent.User{ID: 1}
	require.Equal(t, &Announcement{Text: "Hello", Revision: "revision-1"}, pendingAnnouncement(site, u))
	u.Settings = &types.UserSetting{SeenAnnouncementRevision: "revision-1"}
	require.Nil(t, pendingAnnouncement(site, u))
	site.AnnouncementRevision = "revision-2"
	require.NotNil(t, pendingAnnouncement(site, u))
	site.Announcement = ""
	require.Nil(t, pendingAnnouncement(site, u))
	site.Announcement = "  \n\t  "
	require.Nil(t, pendingAnnouncement(site, u))
}
