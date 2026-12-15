package admin

import (
	"crypto/rand"
	"encoding/hex"
	"strings"
	"time"

	"github.com/cloudreve/Cloudreve/v4/application/dependency"
	"github.com/cloudreve/Cloudreve/v4/ent"
	"github.com/cloudreve/Cloudreve/v4/ent/abusereport"
	"github.com/cloudreve/Cloudreve/v4/ent/auditevent"
	"github.com/cloudreve/Cloudreve/v4/ent/giftcode"
	"github.com/cloudreve/Cloudreve/v4/ent/order"
	"github.com/cloudreve/Cloudreve/v4/pkg/serializer"
	"github.com/cloudreve/Cloudreve/v4/service/vas"
	"github.com/gin-gonic/gin"
)

type (
	AdminListOrdersRequest struct {
		Page     int    `json:"page" binding:"min=1"`
		PageSize int    `json:"page_size" binding:"min=1,max=100"`
		Status   string `json:"status"`
		Type     string `json:"type"`
		Keyword  string `json:"keyword"`
	}

	AdminListOrdersResponse struct {
		Orders []*ent.Order `json:"orders"`
		Total  int          `json:"total"`
	}

	AdminBatchIDsRequest struct {
		IDs []int `json:"ids" binding:"required,min=1"`
	}

	AdminListGiftCodesRequest struct {
		Page     int    `json:"page" binding:"min=1"`
		PageSize int    `json:"page_size" binding:"min=1,max=100"`
		Type     string `json:"type"`
		Used     *bool  `json:"used"`
	}

	AdminListGiftCodesResponse struct {
		Codes []*ent.GiftCode `json:"codes"`
		Total int             `json:"total"`
	}

	AdminCreateGiftCodesRequest struct {
		Type      string     `json:"type" binding:"required,oneof=storage_pack group score"`
		ProductID string     `json:"product_id"`
		Name      string     `json:"name"`
		Q         int64      `json:"q" binding:"min=1"`
		Count     int        `json:"count" binding:"min=1,max=200"`
		Expires   *time.Time `json:"expires"`
	}

	AdminListAuditEventsRequest struct {
		Page      int        `json:"page" binding:"min=1"`
		PageSize  int        `json:"page_size" binding:"min=1,max=100"`
		EventType *int       `json:"event_type"`
		UserID    *int       `json:"user_id"`
		IP        string     `json:"ip"`
		Keyword   string     `json:"keyword"`
		StartTime *time.Time `json:"start_time"`
		EndTime   *time.Time `json:"end_time"`
	}

	AdminListAuditEventsResponse struct {
		Events []*ent.AuditEvent `json:"events"`
		Total  int               `json:"total"`
	}

	AdminListAbuseReportsRequest struct {
		Page     int    `json:"page" binding:"min=1"`
		PageSize int    `json:"page_size" binding:"min=1,max=100"`
		Status   string `json:"status"`
		Category *int   `json:"category"`
	}

	AdminListAbuseReportsResponse struct {
		Reports []*ent.AbuseReport `json:"reports"`
		Total   int                `json:"total"`
	}

	AdminUpdateAbuseReportRequest struct {
		Status       string `json:"status" binding:"required,oneof=pending resolved dismissed"`
		AdminNote    string `json:"admin_note"`
		DeleteTarget bool   `json:"delete_target"`
	}
)

// ListOrders returns paginated VAS orders for admin dashboard.
func ListOrders(c *gin.Context, req *AdminListOrdersRequest) (*AdminListOrdersResponse, error) {
	dep := dependency.FromContext(c)
	q := dep.DBClient().Order.Query().WithUser()
	if req.Status != "" {
		q = q.Where(order.StatusEQ(order.Status(req.Status)))
	}
	if req.Type != "" {
		q = q.Where(order.TypeEQ(order.Type(req.Type)))
	}
	if req.Keyword != "" {
		q = q.Where(order.Or(
			order.OrderNoContains(req.Keyword),
			order.NameContains(req.Keyword),
		))
	}
	total, err := q.Clone().Count(c)
	if err != nil {
		return nil, serializer.NewError(serializer.CodeDBError, "Failed to count orders", err)
	}
	items, err := q.Order(ent.Desc(order.FieldID)).
		Offset((req.Page - 1) * req.PageSize).
		Limit(req.PageSize).
		All(c)
	if err != nil {
		return nil, serializer.NewError(serializer.CodeDBError, "Failed to list orders", err)
	}
	return &AdminListOrdersResponse{Orders: items, Total: total}, nil
}

// FulfillOrderManual allows an admin to manually fulfill a paid/unpaid order.
func FulfillOrderManual(c *gin.Context, orderID int) (*ent.Order, error) {
	dep := dependency.FromContext(c)
	db := dep.DBClient()
	ord, err := db.Order.Get(c, orderID)
	if err != nil {
		return nil, serializer.NewError(serializer.CodeNotFound, "Order not found", err)
	}
	if ord.Status == order.StatusUnpaid {
		now := time.Now()
		_ = db.Order.UpdateOneID(ord.ID).SetStatus(order.StatusPaid).SetPaidAt(now).Exec(c)
		ord.Status = order.StatusPaid
		ord.PaidAt = &now
	}
	if err := vas.FulfillOrder(c, dep, ord); err != nil {
		return nil, err
	}
	return db.Order.Get(c, ord.ID)
}

// DeleteOrders batch-deletes orders.
func DeleteOrders(c *gin.Context, ids []int) error {
	dep := dependency.FromContext(c)
	_, err := dep.DBClient().Order.Delete().Where(order.IDIn(ids...)).Exec(c)
	if err != nil {
		return serializer.NewError(serializer.CodeDBError, "Failed to delete orders", err)
	}
	return nil
}

// ListGiftCodes returns paginated gift codes.
func ListGiftCodes(c *gin.Context, req *AdminListGiftCodesRequest) (*AdminListGiftCodesResponse, error) {
	dep := dependency.FromContext(c)
	q := dep.DBClient().GiftCode.Query()
	if req.Type != "" {
		q = q.Where(giftcode.TypeEQ(giftcode.Type(req.Type)))
	}
	if req.Used != nil {
		q = q.Where(giftcode.UsedEQ(*req.Used))
	}
	total, err := q.Clone().Count(c)
	if err != nil {
		return nil, serializer.NewError(serializer.CodeDBError, "Failed to count gift codes", err)
	}
	items, err := q.Order(ent.Desc(giftcode.FieldID)).
		Offset((req.Page - 1) * req.PageSize).
		Limit(req.PageSize).
		All(c)
	if err != nil {
		return nil, serializer.NewError(serializer.CodeDBError, "Failed to list gift codes", err)
	}
	return &AdminListGiftCodesResponse{Codes: items, Total: total}, nil
}

// CreateGiftCodes generates a batch of cryptographic gift codes.
func CreateGiftCodes(c *gin.Context, req *AdminCreateGiftCodesRequest) ([]*ent.GiftCode, error) {
	dep := dependency.FromContext(c)
	db := dep.DBClient()
	created := make([]*ent.GiftCode, 0, req.Count)
	for i := 0; i < req.Count; i++ {
		raw := make([]byte, 8)
		_, _ = rand.Read(raw)
		code := "CR-" + strings.ToUpper(hex.EncodeToString(raw))
		builder := db.GiftCode.Create().
			SetCode(code).
			SetType(giftcode.Type(req.Type)).
			SetProductID(req.ProductID).
			SetName(req.Name).
			SetQ(req.Q)
		if req.Expires != nil {
			builder.SetExpires(*req.Expires)
		}
		gc, err := builder.Save(c)
		if err != nil {
			return nil, serializer.NewError(serializer.CodeDBError, "Failed to create gift code", err)
		}
		created = append(created, gc)
	}
	return created, nil
}

// DeleteGiftCodes deletes gift codes by ID.
func DeleteGiftCodes(c *gin.Context, ids []int) error {
	dep := dependency.FromContext(c)
	_, err := dep.DBClient().GiftCode.Delete().Where(giftcode.IDIn(ids...)).Exec(c)
	if err != nil {
		return serializer.NewError(serializer.CodeDBError, "Failed to delete gift codes", err)
	}
	return nil
}

// ListAuditEvents queries audit trail events with rich filtering.
func ListAuditEvents(c *gin.Context, req *AdminListAuditEventsRequest) (*AdminListAuditEventsResponse, error) {
	dep := dependency.FromContext(c)
	q := dep.DBClient().AuditEvent.Query()
	if req.EventType != nil {
		q = q.Where(auditevent.EventTypeEQ(*req.EventType))
	}
	if req.UserID != nil && *req.UserID > 0 {
		q = q.Where(auditevent.UserIDEQ(*req.UserID))
	}
	if req.IP != "" {
		q = q.Where(auditevent.IPContains(req.IP))
	}
	if req.Keyword != "" {
		q = q.Where(auditevent.Or(
			auditevent.TargetNameContains(req.Keyword),
			auditevent.UserEmailContains(req.Keyword),
			auditevent.TargetIDContains(req.Keyword),
		))
	}
	if req.StartTime != nil {
		q = q.Where(auditevent.CreatedAtGTE(*req.StartTime))
	}
	if req.EndTime != nil {
		q = q.Where(auditevent.CreatedAtLTE(*req.EndTime))
	}
	total, err := q.Clone().Count(c)
	if err != nil {
		return nil, serializer.NewError(serializer.CodeDBError, "Failed to count audit events", err)
	}
	items, err := q.Order(ent.Desc(auditevent.FieldID)).
		Offset((req.Page - 1) * req.PageSize).
		Limit(req.PageSize).
		All(c)
	if err != nil {
		return nil, serializer.NewError(serializer.CodeDBError, "Failed to list audit events", err)
	}
	return &AdminListAuditEventsResponse{Events: items, Total: total}, nil
}

// DeleteAuditEvents batch-deletes audit events.
func DeleteAuditEvents(c *gin.Context, ids []int) error {
	dep := dependency.FromContext(c)
	_, err := dep.DBClient().AuditEvent.Delete().Where(auditevent.IDIn(ids...)).Exec(c)
	if err != nil {
		return serializer.NewError(serializer.CodeDBError, "Failed to delete audit events", err)
	}
	return nil
}

// ListAbuseReports queries user-submitted abuse reports.
func ListAbuseReports(c *gin.Context, req *AdminListAbuseReportsRequest) (*AdminListAbuseReportsResponse, error) {
	dep := dependency.FromContext(c)
	q := dep.DBClient().AbuseReport.Query()
	if req.Status != "" {
		q = q.Where(abusereport.StatusEQ(abusereport.Status(req.Status)))
	}
	if req.Category != nil {
		q = q.Where(abusereport.CategoryEQ(*req.Category))
	}
	total, err := q.Clone().Count(c)
	if err != nil {
		return nil, serializer.NewError(serializer.CodeDBError, "Failed to count abuse reports", err)
	}
	items, err := q.Order(ent.Desc(abusereport.FieldID)).
		Offset((req.Page - 1) * req.PageSize).
		Limit(req.PageSize).
		All(c)
	if err != nil {
		return nil, serializer.NewError(serializer.CodeDBError, "Failed to list abuse reports", err)
	}
	return &AdminListAbuseReportsResponse{Reports: items, Total: total}, nil
}

// UpdateAbuseReport updates status/note and optionally deletes the reported share or file.
func UpdateAbuseReport(c *gin.Context, id int, req *AdminUpdateAbuseReportRequest) (*ent.AbuseReport, error) {
	dep := dependency.FromContext(c)
	db := dep.DBClient()
	rep, err := db.AbuseReport.Get(c, id)
	if err != nil {
		return nil, serializer.NewError(serializer.CodeNotFound, "Abuse report not found", err)
	}
	if req.DeleteTarget && rep.TargetID > 0 {
		switch rep.TargetType {
		case abusereport.TargetTypeShare:
			_ = db.Share.DeleteOneID(rep.TargetID).Exec(c)
		case abusereport.TargetTypeFile:
			_ = db.File.DeleteOneID(rep.TargetID).Exec(c)
		}
	}
	updated, err := db.AbuseReport.UpdateOneID(id).
		SetStatus(abusereport.Status(req.Status)).
		SetAdminNote(req.AdminNote).
		Save(c)
	if err != nil {
		return nil, serializer.NewError(serializer.CodeDBError, "Failed to update abuse report", err)
	}
	return updated, nil
}

// DeleteAbuseReports batch-deletes abuse reports.
func DeleteAbuseReports(c *gin.Context, ids []int) error {
	dep := dependency.FromContext(c)
	_, err := dep.DBClient().AbuseReport.Delete().Where(abusereport.IDIn(ids...)).Exec(c)
	if err != nil {
		return serializer.NewError(serializer.CodeDBError, "Failed to delete abuse reports", err)
	}
	return nil
}
