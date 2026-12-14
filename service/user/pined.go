package user

import (
	"context"

	"github.com/cloudreve/Cloudreve/v4/ent"
	"github.com/cloudreve/Cloudreve/v4/inventory"
	"github.com/cloudreve/Cloudreve/v4/inventory/types"
	"github.com/cloudreve/Cloudreve/v4/pkg/filemanager/fs"
	"github.com/cloudreve/Cloudreve/v4/pkg/hashid"
)

// ResolveGroupPinned resolves a group's configured default pinned share IDs into read-only PinedFile entries.
// Invalid, expired, or deleted shares are skipped.
func ResolveGroupPinned(ctx context.Context, shareClient inventory.ShareClient, hasher hashid.Encoder, group *ent.Group) []types.PinedFile {
	if shareClient == nil || hasher == nil || group == nil || group.Settings == nil || len(group.Settings.DefaultPinned) == 0 {
		return nil
	}

	shareCtx := context.WithValue(ctx, inventory.LoadShareFile{}, true)
	shareCtx = context.WithValue(shareCtx, inventory.LoadShareUser{}, true)
	shares, err := shareClient.GetByIDs(shareCtx, group.Settings.DefaultPinned)
	if err != nil {
		return nil
	}

	byID := make(map[int]*ent.Share, len(shares))
	for _, s := range shares {
		byID[s.ID] = s
	}

	result := make([]types.PinedFile, 0, len(group.Settings.DefaultPinned))
	seen := make(map[int]struct{}, len(group.Settings.DefaultPinned))
	for _, id := range group.Settings.DefaultPinned {
		if id <= 0 {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}

		s, ok := byID[id]
		if !ok || inventory.IsValidShare(s) != nil || s.Edges.File == nil {
			continue
		}

		uri := fs.NewShareUri(hashid.EncodeShareID(hasher, s.ID), s.Password)
		result = append(result, types.PinedFile{
			Uri:      uri,
			Name:     s.Edges.File.Name,
			ReadOnly: true,
		})
	}

	return result
}

// MergePinned prepends read-only group default pins and appends non-duplicate user pins.
func MergePinned(groupPinned, userPinned []types.PinedFile) []types.PinedFile {
	if len(groupPinned) == 0 {
		return userPinned
	}

	result := make([]types.PinedFile, 0, len(groupPinned)+len(userPinned))
	groupUris := make(map[string]struct{}, len(groupPinned))
	for _, p := range groupPinned {
		p.ReadOnly = true
		result = append(result, p)
		groupUris[p.Uri] = struct{}{}
	}

	for _, p := range userPinned {
		if _, exists := groupUris[p.Uri]; exists {
			continue
		}
		p.ReadOnly = false
		result = append(result, p)
	}

	return result
}

// AttachGroupPinned merges dynamic group default pinned shares onto a built User response.
func AttachGroupPinned(ctx context.Context, shareClient inventory.ShareClient, hasher hashid.Encoder, u *ent.User, userRes *User) {
	if u == nil || u.ID == 0 || userRes == nil || u.Edges.Group == nil {
		return
	}
	groupPinned := ResolveGroupPinned(ctx, shareClient, hasher, u.Edges.Group)
	if len(groupPinned) == 0 {
		return
	}
	userRes.Pined = MergePinned(groupPinned, userRes.Pined)
}