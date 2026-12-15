package audit

import (
	"context"

	"github.com/cloudreve/Cloudreve/v4/ent"
	"github.com/cloudreve/Cloudreve/v4/pkg/logging"
	"github.com/cloudreve/Cloudreve/v4/pkg/setting"
)

// AuditLogType constants matching frontend src/api/explorer.ts exactly.
const (
	EventServerStart              = 0
	EventUserSignup               = 1
	EventEmailSent                = 2
	EventUserActivated            = 3
	EventUserLoginFailed          = 4
	EventUserLogin                = 5
	EventUserTokenRefresh         = 6
	EventFileCreate               = 7
	EventFileRename               = 8
	EventSetFilePermission        = 9
	EventEntityUploaded           = 10
	EventEntityDownloaded         = 11
	EventCopyFrom                 = 12
	EventCopyTo                   = 13
	EventMoveTo                   = 14
	EventDeleteFile               = 15
	EventMoveToTrash              = 16
	EventShare                    = 17
	EventShareLinkViewed          = 18
	EventSetCurrentVersion        = 19
	EventDeleteVersion            = 20
	EventThumbGenerated           = 21
	EventLivePhotoUploaded        = 22
	EventUpdateMetadata           = 23
	EventEditShare                = 24
	EventDeleteShare              = 25
	EventMount                    = 26
	EventRelocate                 = 27
	EventCreateArchive            = 28
	EventExtractArchive           = 29
	EventWebDAVLoginFailed        = 30
	EventWebDAVAccountCreate      = 31
	EventWebDAVAccountUpdate      = 32
	EventWebDAVAccountDelete      = 33
	EventPaymentCreated           = 34
	EventPointsChange             = 35
	EventPaymentPaid              = 36
	EventPaymentFulfilled         = 37
	EventPaymentFulfillFailed     = 38
	EventStorageAdded             = 39
	EventGroupChanged             = 40
	EventUserExceedQuotaNotified  = 41
	EventUserChanged              = 42
	EventGetDirectLink            = 43
	EventLinkAccount              = 44
	EventUnlinkAccount            = 45
	EventChangeNick               = 46
	EventChangeAvatar             = 47
	EventMembershipUnsubscribe    = 48
	EventChangePassword           = 49
	EventEnable2FA                = 50
	EventDisable2FA               = 51
	EventAddPasskey               = 52
	EventRemovePasskey            = 53
	EventRedeemGiftCode           = 54
	EventFileImported             = 55
	EventUpdateView               = 56
	EventDeleteDirectLink         = 57
	EventReportAbuse              = 58
	EventOAuthGrantCreate         = 59
	EventOAuthTokenExchange       = 60
	EventOAuthGrantRevoke         = 61
)

// Entry describes an audit event to persist.
type Entry struct {
	EventType  int
	UserID     *int
	UserEmail  string
	IP         string
	UserAgent  string
	TargetID   string
	TargetName string
	Details    map[string]any
}

// Record persists an audit event if that event type is enabled in settings.
func Record(ctx context.Context, db *ent.Client, sp setting.Provider, l logging.Logger, e Entry) {
	if db == nil {
		return
	}
	if sp != nil {
		enabled := setting.ParseAuditLogEvents(sp.ProAuditLogEventsRaw(ctx))
		if len(enabled) > 0 && !enabled[e.EventType] {
			return
		}
	}

	creator := db.AuditEvent.Create().
		SetEventType(e.EventType).
		SetUserEmail(e.UserEmail).
		SetIP(e.IP).
		SetUserAgent(e.UserAgent).
		SetTargetID(e.TargetID).
		SetTargetName(e.TargetName)
	if e.UserID != nil && *e.UserID > 0 {
		creator.SetUserID(*e.UserID)
	}
	if e.Details != nil {
		creator.SetDetails(e.Details)
	}
	if _, err := creator.Save(ctx); err != nil && l != nil {
		l.Warning("Failed to persist audit event %d: %s", e.EventType, err)
	}
}
