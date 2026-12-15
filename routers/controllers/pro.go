package controllers

import (
	"net/http"
	"strconv"

	"github.com/cloudreve/Cloudreve/v4/inventory"
	"github.com/cloudreve/Cloudreve/v4/pkg/serializer"
	adminsvc "github.com/cloudreve/Cloudreve/v4/service/admin"
	"github.com/cloudreve/Cloudreve/v4/service/explorer"
	usersvc "github.com/cloudreve/Cloudreve/v4/service/user"
	"github.com/cloudreve/Cloudreve/v4/service/vas"
	"github.com/gin-gonic/gin"
)

// ==================== VAS Controllers ====================

func VASGetProducts(c *gin.Context) {
	res, err := vas.GetProducts(c)
	if err != nil {
		c.JSON(http.StatusOK, ErrorResponse(err))
		return
	}
	c.JSON(http.StatusOK, serializer.Response{Data: res})
}

func VASListOrders(c *gin.Context) {
	res, err := vas.ListMyOrders(c)
	if err != nil {
		c.JSON(http.StatusOK, ErrorResponse(err))
		return
	}
	c.JSON(http.StatusOK, serializer.Response{Data: res})
}

func VASListStoragePacks(c *gin.Context) {
	res, err := vas.ListMyStoragePacks(c)
	if err != nil {
		c.JSON(http.StatusOK, ErrorResponse(err))
		return
	}
	c.JSON(http.StatusOK, serializer.Response{Data: res})
}

func VASCreateOrder(c *gin.Context) {
	var req vas.CreateOrderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusOK, ErrorResponse(serializer.NewError(serializer.CodeParamErr, "Invalid parameters", err)))
		return
	}
	res, err := vas.CreateOrder(c, &req)
	if err != nil {
		c.JSON(http.StatusOK, ErrorResponse(err))
		return
	}
	c.JSON(http.StatusOK, serializer.Response{Data: res})
}

func VASPaymentCallback(c *gin.Context) {
	providerID := c.Param("provider")
	orderNo := c.Param("orderNo")
	if err := vas.VerifyGatewayCallback(c, providerID, orderNo); err != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse(err))
		return
	}
	c.String(http.StatusOK, "success")
}

func VASRedeemGiftCode(c *gin.Context) {
	var req vas.RedeemGiftCodeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusOK, ErrorResponse(serializer.NewError(serializer.CodeParamErr, "Invalid parameters", err)))
		return
	}
	res, err := vas.RedeemGiftCode(c, req.Code)
	if err != nil {
		c.JSON(http.StatusOK, ErrorResponse(err))
		return
	}
	c.JSON(http.StatusOK, serializer.Response{Data: res})
}

func VASUnlockShare(c *gin.Context) {
	shareID := c.Param("id")
	res, err := vas.UnlockPaidShare(c, shareID)
	if err != nil {
		c.JSON(http.StatusOK, ErrorResponse(err))
		return
	}
	c.JSON(http.StatusOK, serializer.Response{Data: res})
}

// ==================== Explorer Pro Controllers ====================

func ExplorerRelocatePolicy(c *gin.Context) {
	var req explorer.RelocatePolicyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusOK, ErrorResponse(serializer.NewError(serializer.CodeParamErr, "Invalid parameters", err)))
		return
	}
	res, err := explorer.RelocateStoragePolicy(c, &req)
	if err != nil {
		c.JSON(http.StatusOK, ErrorResponse(err))
		return
	}
	c.JSON(http.StatusOK, serializer.Response{Data: res})
}

func ExplorerUpdateFilePermission(c *gin.Context) {
	var req explorer.UpdateFilePermissionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusOK, ErrorResponse(serializer.NewError(serializer.CodeParamErr, "Invalid parameters", err)))
		return
	}
	res, err := explorer.UpdateFilePermission(c, &req)
	if err != nil {
		c.JSON(http.StatusOK, ErrorResponse(err))
		return
	}
	c.JSON(http.StatusOK, serializer.Response{Data: res})
}

func ExplorerListAvailablePolicies(c *gin.Context) {
	res, err := explorer.ListAvailableStoragePolicies(c)
	if err != nil {
		c.JSON(http.StatusOK, ErrorResponse(err))
		return
	}
	c.JSON(http.StatusOK, serializer.Response{Data: res})
}

func SiteSubmitAbuseReport(c *gin.Context) {
	var req explorer.SubmitAbuseReportRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusOK, ErrorResponse(serializer.NewError(serializer.CodeParamErr, "Invalid parameters", err)))
		return
	}
	res, err := explorer.SubmitAbuseReport(c, &req)
	if err != nil {
		c.JSON(http.StatusOK, ErrorResponse(err))
		return
	}
	c.JSON(http.StatusOK, serializer.Response{Data: res})
}

// ==================== SSO Controllers ====================

func SSOListProviders(c *gin.Context) {
	c.JSON(http.StatusOK, serializer.Response{Data: usersvc.GetEnabledSSOProviders(c)})
}

func SSOPrepare(c *gin.Context) {
	res, err := usersvc.PrepareSSO(c, c.Param("provider"))
	if err != nil {
		c.JSON(http.StatusOK, ErrorResponse(err))
		return
	}
	c.JSON(http.StatusOK, serializer.Response{Data: res})
}

func SSOCallback(c *gin.Context) {
	var req usersvc.SSOCallbackRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusOK, ErrorResponse(serializer.NewError(serializer.CodeParamErr, "Invalid parameters", err)))
		return
	}
	res, err := usersvc.CallbackSSO(c, c.Param("provider"), &req)
	if err != nil {
		c.JSON(http.StatusOK, ErrorResponse(err))
		return
	}
	if res.Action == "login" && res.User != nil {
		c.Set(inventory.UserCtx{}, res.User)
		loginResp, err := usersvc.IssueToken(c)
		if err != nil {
			c.JSON(http.StatusOK, ErrorResponse(err))
			return
		}
		c.JSON(http.StatusOK, serializer.Response{Data: loginResp})
		return
	}
	c.JSON(http.StatusOK, serializer.Response{Data: res})
}

func UserListSSO(c *gin.Context) {
	res, err := usersvc.ListMySSO(c)
	if err != nil {
		c.JSON(http.StatusOK, ErrorResponse(err))
		return
	}
	c.JSON(http.StatusOK, serializer.Response{Data: res})
}

func UserUnbindSSO(c *gin.Context) {
	if err := usersvc.UnbindSSO(c, c.Param("provider")); err != nil {
		c.JSON(http.StatusOK, ErrorResponse(err))
		return
	}
	c.JSON(http.StatusOK, serializer.Response{})
}

// ==================== Admin Pro Controllers ====================

func AdminListOrders(c *gin.Context) {
	var req adminsvc.AdminListOrdersRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusOK, ErrorResponse(serializer.NewError(serializer.CodeParamErr, "Invalid parameters", err)))
		return
	}
	res, err := adminsvc.ListOrders(c, &req)
	if err != nil {
		c.JSON(http.StatusOK, ErrorResponse(err))
		return
	}
	c.JSON(http.StatusOK, serializer.Response{Data: res})
}

func AdminFulfillOrder(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		c.JSON(http.StatusOK, ErrorResponse(serializer.NewError(serializer.CodeParamErr, "Invalid parameters", err)))
		return
	}
	res, err := adminsvc.FulfillOrderManual(c, id)
	if err != nil {
		c.JSON(http.StatusOK, ErrorResponse(err))
		return
	}
	c.JSON(http.StatusOK, serializer.Response{Data: res})
}

func AdminDeleteOrders(c *gin.Context) {
	var req adminsvc.AdminBatchIDsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusOK, ErrorResponse(serializer.NewError(serializer.CodeParamErr, "Invalid parameters", err)))
		return
	}
	if err := adminsvc.DeleteOrders(c, req.IDs); err != nil {
		c.JSON(http.StatusOK, ErrorResponse(err))
		return
	}
	c.JSON(http.StatusOK, serializer.Response{})
}

func AdminListGiftCodes(c *gin.Context) {
	var req adminsvc.AdminListGiftCodesRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusOK, ErrorResponse(serializer.NewError(serializer.CodeParamErr, "Invalid parameters", err)))
		return
	}
	res, err := adminsvc.ListGiftCodes(c, &req)
	if err != nil {
		c.JSON(http.StatusOK, ErrorResponse(err))
		return
	}
	c.JSON(http.StatusOK, serializer.Response{Data: res})
}

func AdminCreateGiftCodes(c *gin.Context) {
	var req adminsvc.AdminCreateGiftCodesRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusOK, ErrorResponse(serializer.NewError(serializer.CodeParamErr, "Invalid parameters", err)))
		return
	}
	res, err := adminsvc.CreateGiftCodes(c, &req)
	if err != nil {
		c.JSON(http.StatusOK, ErrorResponse(err))
		return
	}
	c.JSON(http.StatusOK, serializer.Response{Data: res})
}

func AdminDeleteGiftCodes(c *gin.Context) {
	var req adminsvc.AdminBatchIDsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusOK, ErrorResponse(serializer.NewError(serializer.CodeParamErr, "Invalid parameters", err)))
		return
	}
	if err := adminsvc.DeleteGiftCodes(c, req.IDs); err != nil {
		c.JSON(http.StatusOK, ErrorResponse(err))
		return
	}
	c.JSON(http.StatusOK, serializer.Response{})
}

func AdminListAuditEvents(c *gin.Context) {
	var req adminsvc.AdminListAuditEventsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusOK, ErrorResponse(serializer.NewError(serializer.CodeParamErr, "Invalid parameters", err)))
		return
	}
	res, err := adminsvc.ListAuditEvents(c, &req)
	if err != nil {
		c.JSON(http.StatusOK, ErrorResponse(err))
		return
	}
	c.JSON(http.StatusOK, serializer.Response{Data: res})
}

func AdminDeleteAuditEvents(c *gin.Context) {
	var req adminsvc.AdminBatchIDsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusOK, ErrorResponse(serializer.NewError(serializer.CodeParamErr, "Invalid parameters", err)))
		return
	}
	if err := adminsvc.DeleteAuditEvents(c, req.IDs); err != nil {
		c.JSON(http.StatusOK, ErrorResponse(err))
		return
	}
	c.JSON(http.StatusOK, serializer.Response{})
}

func AdminListAbuseReports(c *gin.Context) {
	var req adminsvc.AdminListAbuseReportsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusOK, ErrorResponse(serializer.NewError(serializer.CodeParamErr, "Invalid parameters", err)))
		return
	}
	res, err := adminsvc.ListAbuseReports(c, &req)
	if err != nil {
		c.JSON(http.StatusOK, ErrorResponse(err))
		return
	}
	c.JSON(http.StatusOK, serializer.Response{Data: res})
}

func AdminUpdateAbuseReport(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		c.JSON(http.StatusOK, ErrorResponse(serializer.NewError(serializer.CodeParamErr, "Invalid parameters", err)))
		return
	}
	var req adminsvc.AdminUpdateAbuseReportRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusOK, ErrorResponse(serializer.NewError(serializer.CodeParamErr, "Invalid parameters", err)))
		return
	}
	res, err := adminsvc.UpdateAbuseReport(c, id, &req)
	if err != nil {
		c.JSON(http.StatusOK, ErrorResponse(err))
		return
	}
	c.JSON(http.StatusOK, serializer.Response{Data: res})
}

func AdminDeleteAbuseReports(c *gin.Context) {
	var req adminsvc.AdminBatchIDsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusOK, ErrorResponse(serializer.NewError(serializer.CodeParamErr, "Invalid parameters", err)))
		return
	}
	if err := adminsvc.DeleteAbuseReports(c, req.IDs); err != nil {
		c.JSON(http.StatusOK, ErrorResponse(err))
		return
	}
	c.JSON(http.StatusOK, serializer.Response{})
}
