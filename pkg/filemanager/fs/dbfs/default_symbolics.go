package dbfs

import (
	"context"
	"fmt"
	"path"
	"strings"

	"github.com/cloudreve/Cloudreve/v4/ent"
	"github.com/cloudreve/Cloudreve/v4/inventory"
	"github.com/cloudreve/Cloudreve/v4/inventory/types"
	"github.com/cloudreve/Cloudreve/v4/pkg/filemanager/fs"
	"github.com/cloudreve/Cloudreve/v4/pkg/hashid"
)

func uniqueSymbolicName(baseName string, isFolder bool, used map[string]struct{}) string {
	candidate := baseName
	if _, exists := used[strings.ToLower(candidate)]; !exists {
		used[strings.ToLower(candidate)] = struct{}{}
		return candidate
	}

	ext := ""
	stem := baseName
	if !isFolder {
		ext = path.Ext(baseName)
		if ext != "" && ext != baseName {
			stem = strings.TrimSuffix(baseName, ext)
		} else {
			ext = ""
		}
	}

	for i := 2; ; i++ {
		candidate = fmt.Sprintf("%s (%d)%s", stem, i, ext)
		if _, exists := used[strings.ToLower(candidate)]; !exists {
			used[strings.ToLower(candidate)] = struct{}{}
			return candidate
		}
	}
}

func (f *DBFS) resolveDefaultPolicyID(ctx context.Context, uid int) (int, error) {
	if f.storagePolicyClient == nil {
		return 0, fmt.Errorf("storage policy client unavailable")
	}

	var owner *ent.User
	if f.user != nil && f.user.ID == uid && f.user.Edges.Group != nil {
		owner = f.user
	} else if f.userClient != nil {
		uCtx := context.WithValue(ctx, inventory.LoadUserGroup{}, true)
		u, err := f.userClient.GetByID(uCtx, uid)
		if err != nil {
			return 0, err
		}
		owner = u
	}

	if owner == nil || owner.Edges.Group == nil {
		return 0, fmt.Errorf("owner group not loaded for user %d", uid)
	}

	policy, err := f.storagePolicyClient.GetByGroup(ctx, owner.Edges.Group)
	if err != nil {
		return 0, err
	}
	return policy.ID, nil
}

func (f *DBFS) isShareSourceInRoot(ctx context.Context, target *ent.File) bool {
	if target == nil || target.Name == "" {
		return false
	}
	current := target
	for depth := 0; depth < 512; depth++ {
		parent, err := f.fileClient.GetParentFile(ctx, current, false)
		if err != nil {
			if ent.IsNotFound(err) {
				return current.Name == inventory.RootFolderName
			}
			return false
		}
		if parent == nil {
			return current.Name == inventory.RootFolderName
		}
		current = parent
	}
	return false
}

// initDefaultSymbolics creates configured default share shortcuts in a newly initialized user root.
// Invalid, expired, deleted, or inaccessible shares are skipped so root initialization never fails.
func (f *DBFS) initDefaultSymbolics(ctx context.Context, root *ent.File, uid int) {
	if root == nil || f.settingClient == nil || f.shareClient == nil || f.hasher == nil {
		return
	}

	shareIDs := f.settingClient.DefaultSymbolics(ctx)
	if len(shareIDs) == 0 {
		return
	}

	shareCtx := context.WithValue(ctx, inventory.LoadShareFile{}, true)
	shareCtx = context.WithValue(shareCtx, inventory.LoadShareUser{}, true)
	shares, err := f.shareClient.GetByIDs(shareCtx, shareIDs)
	if err != nil {
		f.l.Warning("Failed to load default symbolics shares %v: %s", shareIDs, err)
		return
	}

	byID := make(map[int]*ent.Share, len(shares))
	for _, s := range shares {
		byID[s.ID] = s
	}

	usedNames := make(map[string]struct{}, len(shareIDs))
	var policyID int
	policyResolved := false
	var policyErr error

	for _, id := range shareIDs {
		share, ok := byID[id]
		if !ok {
			f.l.Warning("Default symbolic share %d not found, skipping", id)
			continue
		}
		if err := inventory.IsValidShare(share); err != nil {
			f.l.Warning("Default symbolic share %d is not valid (%s), skipping", id, err)
			continue
		}
		target := share.Edges.File
		owner := share.Edges.User
		if target == nil || owner == nil || !f.isShareSourceInRoot(ctx, target) {
			f.l.Warning("Default symbolic share %d target file is unavailable, skipping", id)
			continue
		}

		shareHashID := hashid.EncodeShareID(f.hasher, share.ID)
		ownerHashID := hashid.EncodeUserID(f.hasher, owner.ID)
		redirectStr := fs.NewShareUri(shareHashID, share.Password)
		isFolder := types.FileType(target.Type) == types.FileTypeFolder
		if !isFolder {
			shareUri, err := fs.NewUriFromString(redirectStr)
			if err != nil {
				f.l.Warning("Failed to build redirect URI for default symbolic share %d: %s", id, err)
				continue
			}
			redirectStr = shareUri.Join(target.Name).String()
		}

		metadata := map[string]string{
			MetadataSharedRedirect: redirectStr,
			MetadataSharedOwner:    ownerHashID,
		}
		name := uniqueSymbolicName(target.Name, isFolder, usedNames)

		if isFolder {
			if _, err := f.fileClient.CreateFolder(ctx, root, &inventory.CreateFolderParameters{
				Owner:      uid,
				Name:       name,
				IsSymbolic: true,
				Metadata:   metadata,
			}); err != nil {
				f.l.Warning("Failed to create default symbolic folder for share %d: %s", id, err)
			}
			continue
		}

		if !policyResolved {
			policyID, policyErr = f.resolveDefaultPolicyID(ctx, uid)
			policyResolved = true
		}
		if policyErr != nil || policyID == 0 {
			f.l.Warning("Skipping default symbolic file for share %d: failed to resolve storage policy: %v", id, policyErr)
			continue
		}

		if _, _, _, err := f.fileClient.CreateFile(ctx, root, &inventory.CreateFileParameters{
			FileType:        types.FileTypeFile,
			Name:            name,
			IsSymbolic:      true,
			StoragePolicyID: policyID,
			Metadata:        metadata,
		}); err != nil {
			f.l.Warning("Failed to create default symbolic file for share %d: %s", id, err)
		}
	}
}