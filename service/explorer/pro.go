package explorer

import (
	"fmt"
	"strconv"

	"github.com/cloudreve/Cloudreve/v4/application/dependency"
	"github.com/cloudreve/Cloudreve/v4/ent"
	"github.com/cloudreve/Cloudreve/v4/ent/abusereport"
	"github.com/cloudreve/Cloudreve/v4/ent/file"
	"github.com/cloudreve/Cloudreve/v4/ent/storagepolicy"
	"github.com/cloudreve/Cloudreve/v4/inventory"
	"github.com/cloudreve/Cloudreve/v4/inventory/types"
	"github.com/cloudreve/Cloudreve/v4/pkg/audit"
	"github.com/cloudreve/Cloudreve/v4/pkg/filemanager/driver/loadbalance"
	"github.com/cloudreve/Cloudreve/v4/pkg/hashid"
	"github.com/cloudreve/Cloudreve/v4/pkg/serializer"
	"github.com/gin-gonic/gin"
)

type (
	RelocatePolicyRequest struct {
		FileIDs        []string `json:"file_ids" binding:"required,min=1"`
		TargetPolicyID string   `json:"target_policy_id" binding:"required"`
	}

	RelocatePolicyResponse struct {
		MigratedCount int `json:"migrated_count"`
		TargetPolicy  int `json:"target_policy_id"`
	}

	UpdateFilePermissionRequest struct {
		FileID              string         `json:"file_id" binding:"required"`
		UserPermissions     map[int]string `json:"user_permissions"`
		GroupPermissions    map[int]string `json:"group_permissions"`
		AnonymousPermission string         `json:"anonymous_permission"`
	}

	SubmitAbuseReportRequest struct {
		Category    int    `json:"category"`
		Description string `json:"description" binding:"max=2000"`
		TargetType  string `json:"target_type" binding:"required,oneof=share file user"`
		TargetID    string `json:"target_id" binding:"required"`
		TargetName  string `json:"target_name"`
	}

	FolderDirectLinkItem struct {
		Name string `json:"name"`
		Type int    `json:"type"`
		Size int64  `json:"size"`
	}
)

// RelocateStoragePolicy migrates files to a target storage policy allowed for the user's group.
func RelocateStoragePolicy(c *gin.Context, req *RelocatePolicyRequest) (*RelocatePolicyResponse, error) {
	dep := dependency.FromContext(c)
	db := dep.DBClient()
	u := inventory.UserFromContext(c)

	if u.Edges.Group == nil || !u.Edges.Group.Permissions.Enabled(int(types.GroupPermissionRelocate)) {
		return nil, serializer.NewError(serializer.CodeGroupNotAllowed, "Your user group does not have storage policy migration permission", nil)
	}

	targetPolicyID, err := dep.HashIDEncoder().Decode(req.TargetPolicyID, hashid.PolicyID)
	if err != nil {
		// Fallback to numeric ID if admin/API passed integer string
		if parsed, parseErr := strconv.Atoi(req.TargetPolicyID); parseErr == nil && parsed > 0 {
			targetPolicyID = parsed
		} else {
			return nil, serializer.NewError(serializer.CodeParamErr, "Invalid target storage policy ID", err)
		}
	}

	// Verify target policy is allowed for the user's group (primary or available_policies)
	allowed := u.Edges.Group.StoragePolicyID == targetPolicyID
	if !allowed && u.Edges.Group.Settings != nil {
		for _, pid := range u.Edges.Group.Settings.AvailablePolicies {
			if pid == targetPolicyID {
				allowed = true
				break
			}
		}
	}
	if !allowed && !u.Edges.Group.Permissions.Enabled(int(types.GroupPermissionIsAdmin)) {
		return nil, serializer.NewError(serializer.CodeGroupNotAllowed, "Target storage policy is not available to your group", nil)
	}

	targetPolicy, err := db.StoragePolicy.Get(c, targetPolicyID)
	if err != nil {
		return nil, serializer.NewError(serializer.CodeNotFound, "Target storage policy not found", err)
	}

	// Resolve concrete sub-policy if target is a load_balance policy
	resolvedPolicy := targetPolicy
	if targetPolicy.Type == types.PolicyTypeLoadBalance {
		allPolicies, err := db.StoragePolicy.Query().All(c)
		if err != nil {
			return nil, serializer.NewError(serializer.CodeDBError, "Failed to query storage policies", err)
		}
		pMap := make(map[int]*ent.StoragePolicy, len(allPolicies))
		for _, p := range allPolicies {
			pMap[p.ID] = p
		}
		resolvedPolicy, err = loadbalance.SelectSubPolicy(targetPolicy, pMap)
		if err != nil {
			return nil, serializer.NewError(serializer.CodeInternalSetting, "Failed to select load balance sub-policy", err)
		}
	}

	migrated := 0
	for _, rawID := range req.FileIDs {
		fid, err := dep.HashIDEncoder().Decode(rawID, hashid.FileID)
		if err != nil {
			if parsed, parseErr := strconv.Atoi(rawID); parseErr == nil && parsed > 0 {
				fid = parsed
			} else {
				continue
			}
		}
		f, err := db.File.Query().Where(file.IDEQ(fid), file.OwnerIDEQ(u.ID)).Only(c)
		if err != nil {
			continue
		}
		if err := db.File.UpdateOneID(f.ID).SetStoragePoliciesID(resolvedPolicy.ID).Exec(c); err == nil {
			migrated++
		}
	}

	uid := u.ID
	audit.Record(c, db, dep.SettingProvider(), dep.Logger(), audit.Entry{
		EventType:  audit.EventRelocate,
		UserID:     &uid,
		UserEmail:  u.Email,
		IP:         c.ClientIP(),
		UserAgent:  c.Request.UserAgent(),
		TargetID:   strconv.Itoa(resolvedPolicy.ID),
		TargetName: resolvedPolicy.Name,
		Details:    map[string]any{"migrated_count": migrated},
	})

	return &RelocatePolicyResponse{
		MigratedCount: migrated,
		TargetPolicy:  resolvedPolicy.ID,
	}, nil
}

// UpdateFilePermission sets explicit user/group/anonymous permissions on a file or folder.
func UpdateFilePermission(c *gin.Context, req *UpdateFilePermissionRequest) (*types.FilePermissionSetting, error) {
	dep := dependency.FromContext(c)
	db := dep.DBClient()
	u := inventory.UserFromContext(c)

	if u.Edges.Group == nil {
		return nil, serializer.NewError(serializer.CodeGroupNotAllowed, "User group unavailable", nil)
	}
	if len(req.UserPermissions) > 0 && !u.Edges.Group.Permissions.Enabled(int(types.GroupPermissionSetExplicitUser)) {
		return nil, serializer.NewError(serializer.CodeGroupNotAllowed, "Your group cannot set explicit user file permissions", nil)
	}
	if req.AnonymousPermission != "" && !u.Edges.Group.Permissions.Enabled(int(types.GroupPermissionSetAnonymousPermission)) {
		return nil, serializer.NewError(serializer.CodeGroupNotAllowed, "Your group cannot set anonymous file permissions", nil)
	}

	fid, err := dep.HashIDEncoder().Decode(req.FileID, hashid.FileID)
	if err != nil {
		if parsed, parseErr := strconv.Atoi(req.FileID); parseErr == nil && parsed > 0 {
			fid = parsed
		} else {
			return nil, serializer.NewError(serializer.CodeParamErr, "Invalid file ID", err)
		}
	}

	f, err := db.File.Query().Where(file.IDEQ(fid), file.OwnerIDEQ(u.ID)).Only(c)
	if err != nil {
		return nil, serializer.NewError(serializer.CodeNotFound, "File not found", err)
	}

	props := f.Props
	if props == nil {
		props = &types.FileProps{}
	}
	permSetting := &types.FilePermissionSetting{
		UserPermissions:     req.UserPermissions,
		GroupPermissions:    req.GroupPermissions,
		AnonymousPermission: req.AnonymousPermission,
	}
	props.Permissions = permSetting

	if err := db.File.UpdateOneID(f.ID).SetProps(props).Exec(c); err != nil {
		return nil, serializer.NewError(serializer.CodeDBError, "Failed to update file permissions", err)
	}

	uid := u.ID
	audit.Record(c, db, dep.SettingProvider(), dep.Logger(), audit.Entry{
		EventType:  audit.EventSetFilePermission,
		UserID:     &uid,
		UserEmail:  u.Email,
		IP:         c.ClientIP(),
		UserAgent:  c.Request.UserAgent(),
		TargetID:   req.FileID,
		TargetName: f.Name,
	})

	return permSetting, nil
}

// SubmitAbuseReport submits a public/authenticated abuse report for a share, file, or user.
func SubmitAbuseReport(c *gin.Context, req *SubmitAbuseReportRequest) (*ent.AbuseReport, error) {
	dep := dependency.FromContext(c)
	db := dep.DBClient()

	var targetID int
	switch req.TargetType {
	case "share":
		if decoded, err := dep.HashIDEncoder().Decode(req.TargetID, hashid.ShareID); err == nil {
			targetID = decoded
		}
	case "file":
		if decoded, err := dep.HashIDEncoder().Decode(req.TargetID, hashid.FileID); err == nil {
			targetID = decoded
		}
	case "user":
		if decoded, err := dep.HashIDEncoder().Decode(req.TargetID, hashid.UserID); err == nil {
			targetID = decoded
		}
	}
	if targetID == 0 {
		if parsed, err := strconv.Atoi(req.TargetID); err == nil && parsed > 0 {
			targetID = parsed
		} else {
			return nil, serializer.NewError(serializer.CodeParamErr, "Invalid target ID", nil)
		}
	}

	builder := db.AbuseReport.Create().
		SetCategory(req.Category).
		SetDescription(req.Description).
		SetTargetType(abusereport.TargetType(req.TargetType)).
		SetTargetID(targetID).
		SetTargetName(req.TargetName).
		SetReporterIP(c.ClientIP())

	var reporterID *int
	var reporterEmail string
	if u := inventory.UserFromContext(c); u != nil && !inventory.IsAnonymousUser(u) {
		builder.SetReporterID(u.ID)
		uid := u.ID
		reporterID = &uid
		reporterEmail = u.Email
	}

	rep, err := builder.Save(c)
	if err != nil {
		return nil, serializer.NewError(serializer.CodeDBError, "Failed to submit abuse report", err)
	}

	audit.Record(c, db, dep.SettingProvider(), dep.Logger(), audit.Entry{
		EventType:  audit.EventReportAbuse,
		UserID:     reporterID,
		UserEmail:  reporterEmail,
		IP:         c.ClientIP(),
		UserAgent:  c.Request.UserAgent(),
		TargetID:   fmt.Sprintf("%s:%d", req.TargetType, targetID),
		TargetName: req.TargetName,
		Details:    map[string]any{"category": req.Category},
	})

	return rep, nil
}

// ListAvailableStoragePolicies returns all storage policies available to the current user's group.
func ListAvailableStoragePolicies(c *gin.Context) ([]*ent.StoragePolicy, error) {
	dep := dependency.FromContext(c)
	db := dep.DBClient()
	u := inventory.UserFromContext(c)
	if u == nil || u.Edges.Group == nil {
		return []*ent.StoragePolicy{}, nil
	}

	idSet := map[int]struct{}{}
	ids := make([]int, 0)
	if u.Edges.Group.StoragePolicyID > 0 {
		idSet[u.Edges.Group.StoragePolicyID] = struct{}{}
		ids = append(ids, u.Edges.Group.StoragePolicyID)
	}
	if u.Edges.Group.Settings != nil {
		for _, pid := range u.Edges.Group.Settings.AvailablePolicies {
			if _, ok := idSet[pid]; !ok && pid > 0 {
				idSet[pid] = struct{}{}
				ids = append(ids, pid)
			}
		}
	}
	if len(ids) == 0 {
		return []*ent.StoragePolicy{}, nil
	}

	policies, err := db.StoragePolicy.Query().Where(storagepolicy.IDIn(ids...)).All(c)
	if err != nil {
		return nil, serializer.NewError(serializer.CodeDBError, "Failed to list available policies", err)
	}
	return policies, nil
}
