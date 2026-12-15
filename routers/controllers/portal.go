package controllers

import (
	"strconv"

	"github.com/cloudreve/Cloudreve/v4/application/dependency"
	"github.com/cloudreve/Cloudreve/v4/pkg/serializer"
	portalsvc "github.com/cloudreve/Cloudreve/v4/service/portal"
	"github.com/gin-gonic/gin"
)

// PortalListGroups returns enabled file preview board groups and items for signed-in users.
func PortalListGroups(c *gin.Context) {
	dep := dependency.FromContext(c)
	res, err := portalsvc.ListPublicGroups(c, dep)
	if err != nil {
		c.JSON(200, serializer.Err(c, err))
		return
	}
	c.JSON(200, serializer.Response{Data: res})
}

// PortalServeItemContent streams a portal item's underlying file for in-browser preview or download.
func PortalServeItemContent(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		c.JSON(400, serializer.ErrWithDetails(c, serializer.CodeParamErr, "Invalid item ID", err))
		return
	}
	if err := portalsvc.ServePortalItemContent(c, id); err != nil {
		if !c.Writer.Written() {
			c.JSON(403, serializer.Err(c, err))
		}
	}
}

// AdminPortalListGroups lists all portal groups for admins.
func AdminPortalListGroups(c *gin.Context) {
	dep := dependency.FromContext(c)
	res, err := portalsvc.AdminListGroups(c, dep)
	if err != nil {
		c.JSON(200, serializer.Err(c, err))
		return
	}
	c.JSON(200, serializer.Response{Data: res})
}

// AdminPortalCreateGroup creates a new portal group.
func AdminPortalCreateGroup(c *gin.Context) {
	var req portalsvc.UpsertPortalGroupRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(200, serializer.ErrWithDetails(c, serializer.CodeParamErr, "Invalid request body", err))
		return
	}
	dep := dependency.FromContext(c)
	res, err := portalsvc.AdminCreateGroup(c, dep, &req)
	if err != nil {
		c.JSON(200, serializer.Err(c, err))
		return
	}
	c.JSON(200, serializer.Response{Data: res})
}

// AdminPortalUpdateGroup updates a portal group.
func AdminPortalUpdateGroup(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		c.JSON(200, serializer.ErrWithDetails(c, serializer.CodeParamErr, "Invalid group ID", err))
		return
	}
	var req portalsvc.UpsertPortalGroupRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(200, serializer.ErrWithDetails(c, serializer.CodeParamErr, "Invalid request body", err))
		return
	}
	dep := dependency.FromContext(c)
	res, err := portalsvc.AdminUpdateGroup(c, dep, id, &req)
	if err != nil {
		c.JSON(200, serializer.Err(c, err))
		return
	}
	c.JSON(200, serializer.Response{Data: res})
}

// AdminPortalDeleteGroup deletes a portal group.
func AdminPortalDeleteGroup(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		c.JSON(200, serializer.ErrWithDetails(c, serializer.CodeParamErr, "Invalid group ID", err))
		return
	}
	dep := dependency.FromContext(c)
	if err := portalsvc.AdminDeleteGroup(c, dep, id); err != nil {
		c.JSON(200, serializer.Err(c, err))
		return
	}
	c.JSON(200, serializer.Response{})
}

// AdminPortalReorderGroups updates sort order across portal groups.
func AdminPortalReorderGroups(c *gin.Context) {
	var req portalsvc.ReorderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(200, serializer.ErrWithDetails(c, serializer.CodeParamErr, "Invalid request body", err))
		return
	}
	dep := dependency.FromContext(c)
	if err := portalsvc.AdminReorderGroups(c, dep, req.OrderedIDs); err != nil {
		c.JSON(200, serializer.Err(c, err))
		return
	}
	c.JSON(200, serializer.Response{})
}

// AdminPortalReorderItems updates sort order of items inside a group.
func AdminPortalReorderItems(c *gin.Context) {
	groupID, err := strconv.Atoi(c.Param("id"))
	if err != nil || groupID <= 0 {
		c.JSON(200, serializer.ErrWithDetails(c, serializer.CodeParamErr, "Invalid group ID", err))
		return
	}
	var req portalsvc.ReorderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(200, serializer.ErrWithDetails(c, serializer.CodeParamErr, "Invalid request body", err))
		return
	}
	dep := dependency.FromContext(c)
	if err := portalsvc.AdminReorderItems(c, dep, groupID, req.OrderedIDs); err != nil {
		c.JSON(200, serializer.Err(c, err))
		return
	}
	c.JSON(200, serializer.Response{})
}

// AdminPortalAddItems assigns uploaded Cloudreve files into a portal group.
func AdminPortalAddItems(c *gin.Context) {
	groupID, err := strconv.Atoi(c.Param("id"))
	if err != nil || groupID <= 0 {
		c.JSON(200, serializer.ErrWithDetails(c, serializer.CodeParamErr, "Invalid group ID", err))
		return
	}
	var req portalsvc.AddPortalItemsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(200, serializer.ErrWithDetails(c, serializer.CodeParamErr, "Invalid request body", err))
		return
	}
	dep := dependency.FromContext(c)
	res, err := portalsvc.AdminAddItems(c, dep, groupID, &req)
	if err != nil {
		c.JSON(200, serializer.Err(c, err))
		return
	}
	c.JSON(200, serializer.Response{Data: res})
}

// AdminPortalUpdateItem updates a portal item's metadata or download permission.
func AdminPortalUpdateItem(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		c.JSON(200, serializer.ErrWithDetails(c, serializer.CodeParamErr, "Invalid item ID", err))
		return
	}
	var req portalsvc.UpdatePortalItemRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(200, serializer.ErrWithDetails(c, serializer.CodeParamErr, "Invalid request body", err))
		return
	}
	dep := dependency.FromContext(c)
	res, err := portalsvc.AdminUpdateItem(c, dep, id, &req)
	if err != nil {
		c.JSON(200, serializer.Err(c, err))
		return
	}
	c.JSON(200, serializer.Response{Data: res})
}

// AdminPortalBatchItems performs batch move, download toggle, pin, or delete on items.
func AdminPortalBatchItems(c *gin.Context) {
	var req portalsvc.BatchPortalItemsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(200, serializer.ErrWithDetails(c, serializer.CodeParamErr, "Invalid request body", err))
		return
	}
	dep := dependency.FromContext(c)
	affected, err := portalsvc.AdminBatchItems(c, dep, &req)
	if err != nil {
		c.JSON(200, serializer.Err(c, err))
		return
	}
	c.JSON(200, serializer.Response{Data: gin.H{"affected": affected}})
}

// AdminPortalDeleteItem removes a portal item from its group.
func AdminPortalDeleteItem(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		c.JSON(200, serializer.ErrWithDetails(c, serializer.CodeParamErr, "Invalid item ID", err))
		return
	}
	dep := dependency.FromContext(c)
	if err := portalsvc.AdminDeleteItem(c, dep, id); err != nil {
		c.JSON(200, serializer.Err(c, err))
		return
	}
	c.JSON(200, serializer.Response{})
}

// AdminPortalSearchFiles searches uploaded Cloudreve files for admins to pick into groups.
func AdminPortalSearchFiles(c *gin.Context) {
	keyword := c.Query("keyword")
	category := c.Query("category")
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	dep := dependency.FromContext(c)
	res, err := portalsvc.AdminSearchFiles(c, dep, keyword, category, page, pageSize)
	if err != nil {
		c.JSON(200, serializer.Err(c, err))
		return
	}
	c.JSON(200, serializer.Response{Data: res})
}
