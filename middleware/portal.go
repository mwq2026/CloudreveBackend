package middleware

import (
	"github.com/cloudreve/Cloudreve/v4/ent/user"
	"github.com/cloudreve/Cloudreve/v4/inventory"
	"github.com/cloudreve/Cloudreve/v4/pkg/serializer"
	"github.com/gin-gonic/gin"
)

// DisallowPreviewViewer blocks preview_viewer accounts from accessing standard
// drive, upload, share, workflow, WebDAV, or VAS mutation endpoints.
// Preview viewers are restricted exclusively to the curated File Preview Board (/portal).
func DisallowPreviewViewer() gin.HandlerFunc {
	return func(c *gin.Context) {
		u := inventory.UserFromContext(c)
		if u != nil && u.Role == user.RolePreviewViewer {
			c.JSON(200, serializer.ErrWithDetails(
				c,
				serializer.CodeNoPermissionErr,
				"Preview viewer accounts can only access the file preview board",
				nil,
			))
			c.Abort()
			return
		}
		c.Next()
	}
}
