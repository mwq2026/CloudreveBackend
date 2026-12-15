package portal

import (
	"context"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/cloudreve/Cloudreve/v4/application/dependency"
	"github.com/cloudreve/Cloudreve/v4/ent"
	"github.com/cloudreve/Cloudreve/v4/ent/file"
	"github.com/cloudreve/Cloudreve/v4/ent/portalgroup"
	"github.com/cloudreve/Cloudreve/v4/ent/portalitem"
	"github.com/cloudreve/Cloudreve/v4/ent/predicate"
	"github.com/cloudreve/Cloudreve/v4/inventory"
	"github.com/cloudreve/Cloudreve/v4/inventory/types"
	"github.com/cloudreve/Cloudreve/v4/pkg/filemanager/manager"
	"github.com/cloudreve/Cloudreve/v4/pkg/filemanager/manager/entitysource"
	"github.com/cloudreve/Cloudreve/v4/pkg/serializer"
	"github.com/gin-gonic/gin"
)

type (
	PortalItemDTO struct {
		ID            int       `json:"id"`
		GroupID       int       `json:"group_id"`
		FileID        int       `json:"file_id"`
		FileName      string    `json:"file_name"`
		DisplayName   string    `json:"display_name"`
		Description   string    `json:"description"`
		Tags          []string  `json:"tags"`
		Pinned        bool      `json:"pinned"`
		Views         int       `json:"views"`
		Size          int64     `json:"size"`
		Ext           string    `json:"ext"`
		UpdatedAt     time.Time `json:"updated_at"`
		SortOrder     int       `json:"sort_order"`
		AllowDownload bool      `json:"allow_download"`
		PreviewURL    string    `json:"preview_url"`
		DownloadURL   string    `json:"download_url,omitempty"`
	}

	PortalGroupDTO struct {
		ID          int             `json:"id"`
		Name        string          `json:"name"`
		Category    string          `json:"category"`
		Color       string          `json:"color"`
		Description string          `json:"description"`
		Icon        string          `json:"icon"`
		SortOrder   int             `json:"sort_order"`
		Enabled     bool            `json:"enabled"`
		ItemCount   int             `json:"item_count"`
		Items       []PortalItemDTO `json:"items"`
		CreatedAt   time.Time       `json:"created_at"`
		UpdatedAt   time.Time       `json:"updated_at"`
	}

	UpsertPortalGroupRequest struct {
		Name        string `json:"name" binding:"required"`
		Category    string `json:"category"`
		Color       string `json:"color"`
		Description string `json:"description"`
		Icon        string `json:"icon"`
		SortOrder   int    `json:"sort_order"`
		Enabled     *bool  `json:"enabled"`
	}

	AddPortalItemsRequest struct {
		FileIDs       []int    `json:"file_ids"`
		FileID        int      `json:"file_id"`
		DisplayName   string   `json:"display_name"`
		Description   string   `json:"description"`
		Tags          []string `json:"tags"`
		Pinned        *bool    `json:"pinned"`
		SortOrder     int      `json:"sort_order"`
		AllowDownload *bool    `json:"allow_download"`
	}

	UpdatePortalItemRequest struct {
		GroupID       *int     `json:"group_id"`
		DisplayName   *string  `json:"display_name"`
		Description   *string  `json:"description"`
		Tags          []string `json:"tags"`
		HasTags       bool     `json:"has_tags"`
		Pinned        *bool    `json:"pinned"`
		SortOrder     *int     `json:"sort_order"`
		AllowDownload *bool    `json:"allow_download"`
	}

	ReorderRequest struct {
		OrderedIDs []int `json:"ordered_ids" binding:"required"`
	}

	BatchPortalItemsRequest struct {
		ItemIDs       []int  `json:"item_ids" binding:"required"`
		Action        string `json:"action" binding:"required"` // move, allow_download, pin, delete
		TargetGroupID int    `json:"target_group_id"`
		AllowDownload *bool  `json:"allow_download"`
		Pinned        *bool  `json:"pinned"`
	}

	AdminPortalFileDTO struct {
		ID         int       `json:"id"`
		Name       string    `json:"name"`
		Size       int64     `json:"size"`
		Ext        string    `json:"ext"`
		OwnerID    int       `json:"owner_id"`
		OwnerNick  string    `json:"owner_nick"`
		OwnerEmail string    `json:"owner_email"`
		UpdatedAt  time.Time `json:"updated_at"`
	}

	AdminPortalFileListResponse struct {
		Files    []AdminPortalFileDTO `json:"files"`
		Total    int                  `json:"total"`
		Page     int                  `json:"page"`
		PageSize int                  `json:"page_size"`
	}
)

var fileCategoryExts = map[string][]string{
	"document": {".pdf", ".doc", ".docx", ".xls", ".xlsx", ".ppt", ".pptx", ".txt", ".md", ".rtf", ".csv", ".epub", ".ofd", ".xps"},
	"image":    {".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg", ".bmp", ".heic", ".psd"},
	"media":    {".mp4", ".webm", ".mov", ".mkv", ".mp3", ".wav", ".flac", ".ogg"},
	"archive":  {".zip", ".rar", ".7z", ".tar", ".gz"},
	"code":     {".js", ".ts", ".tsx", ".jsx", ".py", ".go", ".java", ".json", ".yaml", ".yml", ".xml", ".html", ".css"},
}

func sanitizeTags(tags []string) []string {
	if len(tags) == 0 {
		return []string{}
	}
	seen := make(map[string]bool, len(tags))
	out := make([]string, 0, len(tags))
	for _, t := range tags {
		trimmed := strings.TrimSpace(t)
		if trimmed != "" && !seen[trimmed] {
			seen[trimmed] = true
			out = append(out, trimmed)
		}
	}
	return out
}

func buildPortalItemDTO(item *ent.PortalItem) *PortalItemDTO {
	f := item.Edges.File
	if f == nil {
		return nil
	}
	displayName := strings.TrimSpace(item.DisplayName)
	if displayName == "" {
		displayName = f.Name
	}
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(f.Name)), ".")
	previewURL := fmt.Sprintf("/api/v4/portal/items/%d/content", item.ID)
	downloadURL := ""
	if item.AllowDownload {
		downloadURL = fmt.Sprintf("/api/v4/portal/items/%d/content?download=1", item.ID)
	}
	tags := item.Tags
	if tags == nil {
		tags = []string{}
	}
	return &PortalItemDTO{
		ID:            item.ID,
		GroupID:       item.GroupID,
		FileID:        item.FileID,
		FileName:      f.Name,
		DisplayName:   displayName,
		Description:   item.Description,
		Tags:          tags,
		Pinned:        item.Pinned,
		Views:         item.Views,
		Size:          f.Size,
		Ext:           ext,
		UpdatedAt:     f.UpdatedAt,
		SortOrder:     item.SortOrder,
		AllowDownload: item.AllowDownload,
		PreviewURL:    previewURL,
		DownloadURL:   downloadURL,
	}
}

func buildPortalGroupDTO(g *ent.PortalGroup) PortalGroupDTO {
	items := make([]PortalItemDTO, 0, len(g.Edges.Items))
	for _, it := range g.Edges.Items {
		if dto := buildPortalItemDTO(it); dto != nil {
			items = append(items, *dto)
		}
	}
	return PortalGroupDTO{
		ID:          g.ID,
		Name:        g.Name,
		Category:    g.Category,
		Color:       g.Color,
		Description: g.Description,
		Icon:        g.Icon,
		SortOrder:   g.SortOrder,
		Enabled:     g.Enabled,
		ItemCount:   len(items),
		Items:       items,
		CreatedAt:   g.CreatedAt,
		UpdatedAt:   g.UpdatedAt,
	}
}

// ListPublicGroups returns all enabled groups and their curated files for the File Preview Board.
func ListPublicGroups(ctx context.Context, dep dependency.Dep) ([]PortalGroupDTO, error) {
	db := dep.DBClient()
	groups, err := db.PortalGroup.Query().
		Where(portalgroup.EnabledEQ(true)).
		Order(ent.Asc(portalgroup.FieldSortOrder), ent.Asc(portalgroup.FieldID)).
		WithItems(func(q *ent.PortalItemQuery) {
			q.Order(ent.Desc(portalitem.FieldPinned), ent.Asc(portalitem.FieldSortOrder), ent.Asc(portalitem.FieldID)).
				WithFile()
		}).
		All(ctx)
	if err != nil {
		return nil, serializer.NewError(serializer.CodeDBError, "Failed to load preview board groups", err)
	}

	res := make([]PortalGroupDTO, 0, len(groups))
	for _, g := range groups {
		res = append(res, buildPortalGroupDTO(g))
	}
	return res, nil
}

// ServePortalItemContent streams the underlying file entity for a PortalItem (preview or download).
func ServePortalItemContent(c *gin.Context, itemID int) error {
	dep := dependency.FromContext(c)
	db := dep.DBClient()

	item, err := db.PortalItem.Query().
		Where(portalitem.IDEQ(itemID)).
		WithGroup().
		WithFile().
		Only(c)
	if err != nil {
		if ent.IsNotFound(err) {
			return serializer.NewError(serializer.CodeNotFound, "Preview board item not found", err)
		}
		return serializer.NewError(serializer.CodeDBError, "Failed to query preview board item", err)
	}

	if item.Edges.Group == nil || !item.Edges.Group.Enabled {
		u := inventory.UserFromContext(c)
		isAdmin := u != nil && u.Edges.Group != nil && u.Edges.Group.Permissions.Enabled(int(types.GroupPermissionIsAdmin))
		if !isAdmin {
			return serializer.NewError(serializer.CodeNoPermissionErr, "This file group is currently unavailable", nil)
		}
	}

	isDownload := c.Query("download") == "1" || strings.EqualFold(c.Query("download"), "true")
	if isDownload && !item.AllowDownload {
		return serializer.NewError(serializer.CodeNoPermissionErr, "Downloading is disabled for this file", nil)
	}

	targetFile := item.Edges.File
	if targetFile == nil || targetFile.Type != int(types.FileTypeFile) || targetFile.PrimaryEntity == 0 {
		return serializer.NewError(serializer.CodeNotFound, "Underlying file content is unavailable", nil)
	}

	ownerCtx := context.WithValue(c, inventory.LoadUserGroup{}, true)
	owner, err := dep.UserClient().GetByID(ownerCtx, targetFile.OwnerID)
	if err != nil {
		return serializer.NewError(serializer.CodeDBError, "Failed to resolve file owner", err)
	}

	m := manager.NewFileManager(dep, owner)
	defer m.Recycle()

	es, err := m.GetEntitySource(c, targetFile.PrimaryEntity)
	if err != nil {
		return serializer.NewError(serializer.CodeInternalSetting, "Failed to open file stream", err)
	}
	defer es.Close()

	if c.Request.Method == http.MethodGet && c.GetHeader("Range") == "" {
		_, _ = db.PortalItem.UpdateOneID(item.ID).AddViews(1).Save(c)
	}

	displayName := strings.TrimSpace(item.DisplayName)
	if displayName == "" {
		displayName = targetFile.Name
	} else if filepath.Ext(displayName) == "" && filepath.Ext(targetFile.Name) != "" {
		displayName += filepath.Ext(targetFile.Name)
	}

	c.Header("Cache-Control", "private, max-age=300")
	es.Serve(c.Writer, c.Request,
		entitysource.WithDownload(isDownload),
		entitysource.WithDisplayName(displayName),
		entitysource.WithContext(c),
	)
	return nil
}

// AdminListGroups lists all portal groups (including disabled ones) with their items.
func AdminListGroups(ctx context.Context, dep dependency.Dep) ([]PortalGroupDTO, error) {
	db := dep.DBClient()
	groups, err := db.PortalGroup.Query().
		Order(ent.Asc(portalgroup.FieldSortOrder), ent.Asc(portalgroup.FieldID)).
		WithItems(func(q *ent.PortalItemQuery) {
			q.Order(ent.Desc(portalitem.FieldPinned), ent.Asc(portalitem.FieldSortOrder), ent.Asc(portalitem.FieldID)).
				WithFile()
		}).
		All(ctx)
	if err != nil {
		return nil, serializer.NewError(serializer.CodeDBError, "Failed to list portal groups", err)
	}

	res := make([]PortalGroupDTO, 0, len(groups))
	for _, g := range groups {
		res = append(res, buildPortalGroupDTO(g))
	}
	return res, nil
}

// AdminCreateGroup creates a new file preview board group.
func AdminCreateGroup(ctx context.Context, dep dependency.Dep, req *UpsertPortalGroupRequest) (*PortalGroupDTO, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, serializer.NewError(serializer.CodeParamErr, "Group name is required", nil)
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	g, err := dep.DBClient().PortalGroup.Create().
		SetName(name).
		SetCategory(strings.TrimSpace(req.Category)).
		SetColor(strings.TrimSpace(req.Color)).
		SetDescription(strings.TrimSpace(req.Description)).
		SetIcon(strings.TrimSpace(req.Icon)).
		SetSortOrder(req.SortOrder).
		SetEnabled(enabled).
		Save(ctx)
	if err != nil {
		return nil, serializer.NewError(serializer.CodeDBError, "Failed to create portal group", err)
	}
	dto := buildPortalGroupDTO(g)
	return &dto, nil
}

// AdminUpdateGroup updates an existing file preview board group.
func AdminUpdateGroup(ctx context.Context, dep dependency.Dep, groupID int, req *UpsertPortalGroupRequest) (*PortalGroupDTO, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, serializer.NewError(serializer.CodeParamErr, "Group name is required", nil)
	}
	upd := dep.DBClient().PortalGroup.UpdateOneID(groupID).
		SetName(name).
		SetCategory(strings.TrimSpace(req.Category)).
		SetColor(strings.TrimSpace(req.Color)).
		SetDescription(strings.TrimSpace(req.Description)).
		SetIcon(strings.TrimSpace(req.Icon)).
		SetSortOrder(req.SortOrder)
	if req.Enabled != nil {
		upd.SetEnabled(*req.Enabled)
	}
	if _, err := upd.Save(ctx); err != nil {
		if ent.IsNotFound(err) {
			return nil, serializer.NewError(serializer.CodeNotFound, "Portal group not found", err)
		}
		return nil, serializer.NewError(serializer.CodeDBError, "Failed to update portal group", err)
	}
	g, err := dep.DBClient().PortalGroup.Query().
		Where(portalgroup.IDEQ(groupID)).
		WithItems(func(q *ent.PortalItemQuery) {
			q.Order(ent.Desc(portalitem.FieldPinned), ent.Asc(portalitem.FieldSortOrder), ent.Asc(portalitem.FieldID)).WithFile()
		}).
		Only(ctx)
	if err != nil {
		return nil, serializer.NewError(serializer.CodeDBError, "Failed to reload portal group", err)
	}
	dto := buildPortalGroupDTO(g)
	return &dto, nil
}

// AdminDeleteGroup deletes a group and removes all item assignments in that group (preserving underlying files).
func AdminDeleteGroup(ctx context.Context, dep dependency.Dep, groupID int) error {
	db := dep.DBClient()
	if _, err := db.PortalItem.Delete().Where(portalitem.GroupIDEQ(groupID)).Exec(ctx); err != nil {
		return serializer.NewError(serializer.CodeDBError, "Failed to remove group items", err)
	}
	if err := db.PortalGroup.DeleteOneID(groupID).Exec(ctx); err != nil {
		if ent.IsNotFound(err) {
			return serializer.NewError(serializer.CodeNotFound, "Portal group not found", err)
		}
		return serializer.NewError(serializer.CodeDBError, "Failed to delete portal group", err)
	}
	return nil
}

// AdminReorderGroups updates sort_order for groups according to orderedIDs.
func AdminReorderGroups(ctx context.Context, dep dependency.Dep, orderedIDs []int) error {
	db := dep.DBClient()
	for idx, id := range orderedIDs {
		if id <= 0 {
			continue
		}
		if _, err := db.PortalGroup.Update().
			Where(portalgroup.IDEQ(id)).
			SetSortOrder(idx).
			Save(ctx); err != nil {
			return serializer.NewError(serializer.CodeDBError, "Failed to reorder portal groups", err)
		}
	}
	return nil
}

// AdminReorderItems updates sort_order for items within a group according to orderedIDs.
func AdminReorderItems(ctx context.Context, dep dependency.Dep, groupID int, orderedIDs []int) error {
	db := dep.DBClient()
	for idx, id := range orderedIDs {
		if id <= 0 {
			continue
		}
		if _, err := db.PortalItem.Update().
			Where(portalitem.IDEQ(id), portalitem.GroupIDEQ(groupID)).
			SetSortOrder(idx).
			Save(ctx); err != nil {
			return serializer.NewError(serializer.CodeDBError, "Failed to reorder portal items", err)
		}
	}
	return nil
}

// AdminAddItems assigns one or more uploaded Cloudreve files into a PortalGroup.
func AdminAddItems(ctx context.Context, dep dependency.Dep, groupID int, req *AddPortalItemsRequest) ([]PortalItemDTO, error) {
	db := dep.DBClient()
	exists, err := db.PortalGroup.Query().Where(portalgroup.IDEQ(groupID)).Exist(ctx)
	if err != nil {
		return nil, serializer.NewError(serializer.CodeDBError, "Failed to verify portal group", err)
	}
	if !exists {
		return nil, serializer.NewError(serializer.CodeNotFound, "Portal group not found", nil)
	}

	ids := make([]int, 0, len(req.FileIDs)+1)
	seen := make(map[int]bool)
	for _, id := range req.FileIDs {
		if id > 0 && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	if req.FileID > 0 && !seen[req.FileID] {
		seen[req.FileID] = true
		ids = append(ids, req.FileID)
	}
	if len(ids) == 0 {
		return nil, serializer.NewError(serializer.CodeParamErr, "At least one file_id is required", nil)
	}

	allowDownload := true
	if req.AllowDownload != nil {
		allowDownload = *req.AllowDownload
	}
	pinned := false
	if req.Pinned != nil {
		pinned = *req.Pinned
	}
	tags := sanitizeTags(req.Tags)

	files, err := db.File.Query().
		Where(file.IDIn(ids...), file.TypeEQ(int(types.FileTypeFile))).
		All(ctx)
	if err != nil {
		return nil, serializer.NewError(serializer.CodeDBError, "Failed to query selected files", err)
	}
	fileMap := make(map[int]*ent.File, len(files))
	for _, f := range files {
		fileMap[f.ID] = f
	}

	created := make([]PortalItemDTO, 0, len(ids))
	for idx, fid := range ids {
		f, ok := fileMap[fid]
		if !ok {
			continue
		}
		dup, _ := db.PortalItem.Query().
			Where(portalitem.GroupIDEQ(groupID), portalitem.FileIDEQ(fid)).
			Exist(ctx)
		if dup {
			continue
		}
		displayName := strings.TrimSpace(req.DisplayName)
		if displayName == "" || len(ids) > 1 {
			displayName = f.Name
		}
		item, err := db.PortalItem.Create().
			SetGroupID(groupID).
			SetFileID(fid).
			SetDisplayName(displayName).
			SetDescription(strings.TrimSpace(req.Description)).
			SetTags(tags).
			SetPinned(pinned).
			SetSortOrder(req.SortOrder + idx).
			SetAllowDownload(allowDownload).
			Save(ctx)
		if err != nil {
			return nil, serializer.NewError(serializer.CodeDBError, "Failed to add file to portal group", err)
		}
		item.Edges.File = f
		if dto := buildPortalItemDTO(item); dto != nil {
			created = append(created, *dto)
		}
	}
	return created, nil
}

// AdminUpdateItem modifies display_name, description, tags, pinned, sort_order, allow_download, or moves group_id.
func AdminUpdateItem(ctx context.Context, dep dependency.Dep, itemID int, req *UpdatePortalItemRequest) (*PortalItemDTO, error) {
	db := dep.DBClient()
	upd := db.PortalItem.UpdateOneID(itemID)
	if req.GroupID != nil && *req.GroupID > 0 {
		upd.SetGroupID(*req.GroupID)
	}
	if req.DisplayName != nil {
		upd.SetDisplayName(strings.TrimSpace(*req.DisplayName))
	}
	if req.Description != nil {
		upd.SetDescription(strings.TrimSpace(*req.Description))
	}
	if req.HasTags || req.Tags != nil {
		upd.SetTags(sanitizeTags(req.Tags))
	}
	if req.Pinned != nil {
		upd.SetPinned(*req.Pinned)
	}
	if req.SortOrder != nil {
		upd.SetSortOrder(*req.SortOrder)
	}
	if req.AllowDownload != nil {
		upd.SetAllowDownload(*req.AllowDownload)
	}
	if _, err := upd.Save(ctx); err != nil {
		if ent.IsNotFound(err) {
			return nil, serializer.NewError(serializer.CodeNotFound, "Portal item not found", err)
		}
		return nil, serializer.NewError(serializer.CodeDBError, "Failed to update portal item", err)
	}
	item, err := db.PortalItem.Query().
		Where(portalitem.IDEQ(itemID)).
		WithFile().
		Only(ctx)
	if err != nil {
		return nil, serializer.NewError(serializer.CodeDBError, "Failed to reload portal item", err)
	}
	return buildPortalItemDTO(item), nil
}

// AdminBatchItems performs batch move, allow_download, pin, or delete on multiple portal items.
func AdminBatchItems(ctx context.Context, dep dependency.Dep, req *BatchPortalItemsRequest) (int, error) {
	if len(req.ItemIDs) == 0 {
		return 0, serializer.NewError(serializer.CodeParamErr, "item_ids is required", nil)
	}
	db := dep.DBClient()
	switch req.Action {
	case "delete":
		n, err := db.PortalItem.Delete().Where(portalitem.IDIn(req.ItemIDs...)).Exec(ctx)
		if err != nil {
			return 0, serializer.NewError(serializer.CodeDBError, "Failed to batch delete portal items", err)
		}
		return n, nil
	case "allow_download":
		if req.AllowDownload == nil {
			return 0, serializer.NewError(serializer.CodeParamErr, "allow_download is required", nil)
		}
		n, err := db.PortalItem.Update().Where(portalitem.IDIn(req.ItemIDs...)).SetAllowDownload(*req.AllowDownload).Save(ctx)
		if err != nil {
			return 0, serializer.NewError(serializer.CodeDBError, "Failed to batch update download permission", err)
		}
		return n, nil
	case "pin":
		if req.Pinned == nil {
			return 0, serializer.NewError(serializer.CodeParamErr, "pinned is required", nil)
		}
		n, err := db.PortalItem.Update().Where(portalitem.IDIn(req.ItemIDs...)).SetPinned(*req.Pinned).Save(ctx)
		if err != nil {
			return 0, serializer.NewError(serializer.CodeDBError, "Failed to batch update pinned state", err)
		}
		return n, nil
	case "move":
		if req.TargetGroupID <= 0 {
			return 0, serializer.NewError(serializer.CodeParamErr, "target_group_id is required", nil)
		}
		exists, err := db.PortalGroup.Query().Where(portalgroup.IDEQ(req.TargetGroupID)).Exist(ctx)
		if err != nil || !exists {
			return 0, serializer.NewError(serializer.CodeNotFound, "Target portal group not found", err)
		}
		items, err := db.PortalItem.Query().Where(portalitem.IDIn(req.ItemIDs...)).All(ctx)
		if err != nil {
			return 0, serializer.NewError(serializer.CodeDBError, "Failed to query portal items", err)
		}
		moved := 0
		for _, it := range items {
			if it.GroupID == req.TargetGroupID {
				continue
			}
			dup, _ := db.PortalItem.Query().
				Where(portalitem.GroupIDEQ(req.TargetGroupID), portalitem.FileIDEQ(it.FileID)).
				Exist(ctx)
			if dup {
				// Already present in destination group; remove duplicate source entry cleanly.
				_ = db.PortalItem.DeleteOneID(it.ID).Exec(ctx)
				moved++
				continue
			}
			if _, err := db.PortalItem.UpdateOneID(it.ID).SetGroupID(req.TargetGroupID).Save(ctx); err != nil {
				return moved, serializer.NewError(serializer.CodeDBError, "Failed to move portal item", err)
			}
			moved++
		}
		return moved, nil
	default:
		return 0, serializer.NewError(serializer.CodeParamErr, "Unsupported batch action", nil)
	}
}

// AdminDeleteItem removes a file assignment from a portal group without deleting the underlying Cloudreve file.
func AdminDeleteItem(ctx context.Context, dep dependency.Dep, itemID int) error {
	if err := dep.DBClient().PortalItem.DeleteOneID(itemID).Exec(ctx); err != nil {
		if ent.IsNotFound(err) {
			return serializer.NewError(serializer.CodeNotFound, "Portal item not found", err)
		}
		return serializer.NewError(serializer.CodeDBError, "Failed to delete portal item", err)
	}
	return nil
}

// AdminSearchFiles lists uploaded regular files in Cloudreve with keyword and optional category filter.
func AdminSearchFiles(ctx context.Context, dep dependency.Dep, keyword, category string, page, pageSize int) (*AdminPortalFileListResponse, error) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}

	q := dep.DBClient().File.Query().
		Where(
			file.TypeEQ(int(types.FileTypeFile)),
			file.PrimaryEntityGT(0),
		)
	if kw := strings.TrimSpace(keyword); kw != "" {
		q = q.Where(file.NameContainsFold(kw))
	}
	if exts, ok := fileCategoryExts[strings.ToLower(strings.TrimSpace(category))]; ok && len(exts) > 0 {
		preds := make([]predicate.File, 0, len(exts))
		for _, ext := range exts {
			preds = append(preds, file.NameHasSuffix(ext), file.NameHasSuffix(strings.ToUpper(ext)))
		}
		q = q.Where(file.Or(preds...))
	}

	total, err := q.Clone().Count(ctx)
	if err != nil {
		return nil, serializer.NewError(serializer.CodeDBError, "Failed to count files", err)
	}

	files, err := q.WithOwner().
		Order(ent.Desc(file.FieldUpdatedAt), ent.Desc(file.FieldID)).
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		All(ctx)
	if err != nil {
		return nil, serializer.NewError(serializer.CodeDBError, "Failed to list files", err)
	}

	out := make([]AdminPortalFileDTO, 0, len(files))
	for _, f := range files {
		nick, email := "", ""
		if f.Edges.Owner != nil {
			nick = f.Edges.Owner.Nick
			email = f.Edges.Owner.Email
		}
		out = append(out, AdminPortalFileDTO{
			ID:         f.ID,
			Name:       f.Name,
			Size:       f.Size,
			Ext:        strings.TrimPrefix(strings.ToLower(filepath.Ext(f.Name)), "."),
			OwnerID:    f.OwnerID,
			OwnerNick:  nick,
			OwnerEmail: email,
			UpdatedAt:  f.UpdatedAt,
		})
	}

	return &AdminPortalFileListResponse{
		Files:    out,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	}, nil
}
