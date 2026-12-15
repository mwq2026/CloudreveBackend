package vas

import (
	"context"
	"crypto/hmac"
	"crypto/md5"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/cloudreve/Cloudreve/v4/application/dependency"
	"github.com/cloudreve/Cloudreve/v4/ent"
	"github.com/cloudreve/Cloudreve/v4/ent/auditevent"
	"github.com/cloudreve/Cloudreve/v4/ent/giftcode"
	"github.com/cloudreve/Cloudreve/v4/ent/order"
	"github.com/cloudreve/Cloudreve/v4/ent/share"
	"github.com/cloudreve/Cloudreve/v4/ent/storagepack"
	"github.com/cloudreve/Cloudreve/v4/ent/user"
	"github.com/cloudreve/Cloudreve/v4/inventory"
	"github.com/cloudreve/Cloudreve/v4/inventory/types"
	"github.com/cloudreve/Cloudreve/v4/pkg/audit"
	"github.com/cloudreve/Cloudreve/v4/pkg/hashid"
	"github.com/cloudreve/Cloudreve/v4/pkg/serializer"
	"github.com/cloudreve/Cloudreve/v4/pkg/setting"
	"github.com/gin-gonic/gin"
)

type (
	PublicPaymentProvider struct {
		ID   string `json:"id"`
		Name string `json:"name"`
		Type string `json:"type"`
	}

	VASProductsResponse struct {
		Enabled         bool                    `json:"enabled"`
		Currency        string                  `json:"currency"`
		CurrencySymbol  string                  `json:"currency_symbol"`
		CurrencyUnit    int64                   `json:"currency_unit"`
		CreditPrice     int64                   `json:"credit_price"`
		ShareScoreRate  int                     `json:"share_score_rate"`
		Providers       []PublicPaymentProvider `json:"providers"`
		StorageProducts []setting.StorageProduct `json:"storage_products"`
		GroupProducts   []setting.GroupProduct   `json:"group_products"`
		UserScore       int                     `json:"user_score"`
		GroupExpires    *time.Time              `json:"group_expires,omitempty"`
	}

	CreateOrderRequest struct {
		Type      string `json:"type" binding:"required,oneof=storage_pack group score"`
		ProductID string `json:"product_id"`
		Num       int    `json:"num" binding:"min=1,max=100000"`
		Method    string `json:"method" binding:"required"` // points or payment provider id
	}

	CreateOrderResponse struct {
		Order      *ent.Order `json:"order"`
		PaymentURL string     `json:"payment_url,omitempty"`
		QRCode     string     `json:"qr_code,omitempty"`
	}

	RedeemGiftCodeRequest struct {
		Code string `json:"code" binding:"required,min=4,max=64"`
	}

	UnlockShareResponse struct {
		Unlocked  bool `json:"unlocked"`
		Remaining int  `json:"remaining_score"`
	}
)

func generateOrderNo() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return fmt.Sprintf("CR%s%s", time.Now().Format("20060102150405"), strings.ToUpper(hex.EncodeToString(b)))
}

// GetProducts returns public VAS products, currency, and user's current score/expiration.
func GetProducts(c *gin.Context) (*VASProductsResponse, error) {
	dep := dependency.FromContext(c)
	cfg := setting.ParseVASConfig(c, dep.SettingProvider())

	providers := make([]PublicPaymentProvider, 0, len(cfg.Payment.Providers))
	for _, p := range cfg.Payment.Providers {
		if p.Enabled {
			providers = append(providers, PublicPaymentProvider{
				ID:   p.ID,
				Name: p.Name,
				Type: p.Type,
			})
		}
	}

	resp := &VASProductsResponse{
		Enabled:         cfg.Enabled,
		Currency:        cfg.Payment.Currency,
		CurrencySymbol:  cfg.Payment.CurrencySymbol,
		CurrencyUnit:    cfg.Payment.CurrencyUnit,
		CreditPrice:     cfg.CreditPrice,
		ShareScoreRate:  cfg.ShareScoreRate,
		Providers:       providers,
		StorageProducts: cfg.StorageProducts,
		GroupProducts:   cfg.GroupProducts,
	}

	if u := inventory.UserFromContext(c); u != nil && !inventory.IsAnonymousUser(u) {
		if fresh, err := dep.DBClient().User.Get(c, u.ID); err == nil {
			resp.UserScore = fresh.Score
			resp.GroupExpires = fresh.GroupExpires
		}
	}
	return resp, nil
}

// ListMyOrders returns the current user's VAS orders.
func ListMyOrders(c *gin.Context) ([]*ent.Order, error) {
	dep := dependency.FromContext(c)
	u := inventory.UserFromContext(c)
	orders, err := dep.DBClient().Order.Query().
		Where(order.UserIDEQ(u.ID)).
		Order(ent.Desc(order.FieldCreatedAt)).
		Limit(100).
		All(c)
	if err != nil {
		return nil, serializer.NewError(serializer.CodeDBError, "Failed to list orders", err)
	}
	return orders, nil
}

// ListMyStoragePacks returns the current user's active storage packs.
func ListMyStoragePacks(c *gin.Context) ([]*ent.StoragePack, error) {
	dep := dependency.FromContext(c)
	u := inventory.UserFromContext(c)
	packs, err := dep.DBClient().StoragePack.Query().
		Where(storagepack.UserIDEQ(u.ID), storagepack.ExpiredTimeGT(time.Now())).
		Order(ent.Desc(storagepack.FieldExpiredTime)).
		All(c)
	if err != nil {
		return nil, serializer.NewError(serializer.CodeDBError, "Failed to list storage packs", err)
	}
	return packs, nil
}

// TotalActiveStoragePackSize calculates total extra storage bytes from active storage packs.
func TotalActiveStoragePackSize(ctx context.Context, db *ent.Client, userID int) int64 {
	if db == nil || userID <= 0 {
		return 0
	}
	packs, err := db.StoragePack.Query().
		Where(storagepack.UserIDEQ(userID), storagepack.ExpiredTimeGT(time.Now())).
		All(ctx)
	if err != nil {
		return 0
	}
	var total int64
	for _, p := range packs {
		total += p.Size
	}
	return total
}

// CreateOrder creates a new VAS order and fulfills immediately if paid via points,
// or generates a signed payment URL for external gateways.
func CreateOrder(c *gin.Context, req *CreateOrderRequest) (*CreateOrderResponse, error) {
	dep := dependency.FromContext(c)
	db := dep.DBClient()
	sp := dep.SettingProvider()
	cfg := setting.ParseVASConfig(c, sp)
	if !cfg.Enabled {
		return nil, serializer.NewError(serializer.CodeFeatureNotEnabled, "Value-added services are not enabled", nil)
	}

	u := inventory.UserFromContext(c)
	freshUser, err := db.User.Get(c, u.ID)
	if err != nil {
		return nil, serializer.NewError(serializer.CodeDBError, "Failed to load user", err)
	}

	var (
		name       string
		unitPrice  int64
		unitScore  int
		orderProps = &types.OrderProps{}
	)

	switch req.Type {
	case "storage_pack":
		var found *setting.StorageProduct
		for i := range cfg.StorageProducts {
			if cfg.StorageProducts[i].ID == req.ProductID {
				found = &cfg.StorageProducts[i]
				break
			}
		}
		if found == nil {
			return nil, serializer.NewError(serializer.CodeNotFound, "Storage product not found", nil)
		}
		name = found.Name
		unitPrice = found.Price
		unitScore = found.Score
		orderProps.StorageSize = found.Size * int64(req.Num)
		orderProps.DurationDays = int(found.Time / 86400)
		if orderProps.DurationDays <= 0 {
			orderProps.DurationDays = 30
		}
	case "group":
		var found *setting.GroupProduct
		for i := range cfg.GroupProducts {
			if cfg.GroupProducts[i].ID == req.ProductID {
				found = &cfg.GroupProducts[i]
				break
			}
		}
		if found == nil {
			return nil, serializer.NewError(serializer.CodeNotFound, "Group product not found", nil)
		}
		name = found.Name
		unitPrice = found.Price
		unitScore = found.Score
		orderProps.TargetGroupID = found.GroupID
		orderProps.DurationDays = int(found.Time/86400) * req.Num
		if orderProps.DurationDays <= 0 {
			orderProps.DurationDays = 30 * req.Num
		}
	case "score":
		if req.Method == "points" {
			return nil, serializer.NewError(serializer.CodeParamErr, "Cannot buy points with points", nil)
		}
		name = fmt.Sprintf("%d Points", req.Num)
		unitPrice = cfg.CreditPrice
		orderProps.Points = req.Num
	}

	orderNo := generateOrderNo()
	totalPrice := unitPrice * int64(req.Num)
	totalScore := unitScore * req.Num

	if req.Method == "points" {
		if unitScore <= 0 {
			return nil, serializer.NewError(serializer.CodeParamErr, "This product cannot be purchased with points", nil)
		}
		if freshUser.Score < totalScore {
			return nil, serializer.NewError(serializer.CodeInsufficientCredit, "Insufficient points balance", nil)
		}
		// Deduct points and create paid order
		if err := db.User.UpdateOneID(freshUser.ID).AddScore(-totalScore).Exec(c); err != nil {
			return nil, serializer.NewError(serializer.CodeDBError, "Failed to deduct points", err)
		}
		now := time.Now()
		ord, err := db.Order.Create().
			SetOrderNo(orderNo).
			SetType(order.Type(req.Type)).
			SetMethod("points").
			SetProductID(req.ProductID).
			SetName(name).
			SetNum(req.Num).
			SetPrice(int64(totalScore)).
			SetCurrency("POINTS").
			SetStatus(order.StatusPaid).
			SetPaidAt(now).
			SetUserID(freshUser.ID).
			SetProps(orderProps).
			Save(c)
		if err != nil {
			return nil, serializer.NewError(serializer.CodeDBError, "Failed to create order", err)
		}
		if err := FulfillOrder(c, dep, ord); err != nil {
			return nil, err
		}
		ord, _ = db.Order.Get(c, ord.ID)
		uid := freshUser.ID
		audit.Record(c, db, sp, dep.Logger(), audit.Entry{
			EventType:  audit.EventPointsChange,
			UserID:     &uid,
			UserEmail:  freshUser.Email,
			IP:         c.ClientIP(),
			UserAgent:  c.Request.UserAgent(),
			TargetID:   ord.OrderNo,
			TargetName: ord.Name,
			Details:    map[string]any{"delta": -totalScore, "reason": "order_purchase"},
		})
		return &CreateOrderResponse{Order: ord}, nil
	}

	// External payment provider
	var provider *setting.PaymentProviderConfig
	for i := range cfg.Payment.Providers {
		if cfg.Payment.Providers[i].ID == req.Method && cfg.Payment.Providers[i].Enabled {
			provider = &cfg.Payment.Providers[i]
			break
		}
	}
	if provider == nil {
		return nil, serializer.NewError(serializer.CodeNotFound, "Payment provider not found or disabled", nil)
	}

	siteURL := sp.SiteURL(c).String()
	callbackURL := fmt.Sprintf("%s/api/v4/vas/payment/callback/%s/%s", strings.TrimRight(siteURL, "/"), provider.ID, orderNo)
	payURL := buildProviderPaymentURL(provider, orderNo, name, totalPrice, cfg.Payment.Currency, cfg.Payment.CurrencyUnit, callbackURL)
	orderProps.PaymentURL = payURL

	ord, err := db.Order.Create().
		SetOrderNo(orderNo).
		SetType(order.Type(req.Type)).
		SetMethod(provider.ID).
		SetProductID(req.ProductID).
		SetName(name).
		SetNum(req.Num).
		SetPrice(totalPrice).
		SetCurrency(cfg.Payment.Currency).
		SetStatus(order.StatusUnpaid).
		SetUserID(freshUser.ID).
		SetProps(orderProps).
		Save(c)
	if err != nil {
		return nil, serializer.NewError(serializer.CodeDBError, "Failed to create order", err)
	}

	uid := freshUser.ID
	audit.Record(c, db, sp, dep.Logger(), audit.Entry{
		EventType:  audit.EventPaymentCreated,
		UserID:     &uid,
		UserEmail:  freshUser.Email,
		IP:         c.ClientIP(),
		UserAgent:  c.Request.UserAgent(),
		TargetID:   ord.OrderNo,
		TargetName: ord.Name,
		Details:    map[string]any{"price": totalPrice, "method": provider.ID},
	})

	return &CreateOrderResponse{
		Order:      ord,
		PaymentURL: payURL,
	}, nil
}

func buildProviderPaymentURL(p *setting.PaymentProviderConfig, orderNo, name string, amount int64, currency string, unit int64, notifyURL string) string {
	if unit <= 0 {
		unit = 100
	}
	decimalAmount := fmt.Sprintf("%.2f", float64(amount)/float64(unit))
	endpoint := strings.TrimRight(p.Endpoint, "/")
	if endpoint == "" {
		switch p.Type {
		case "alipay":
			endpoint = "https://openapi.alipay.com/gateway.do"
		case "stripe":
			endpoint = "https://checkout.stripe.com/pay"
		default:
			endpoint = notifyURL
		}
	}

	params := url.Values{}
	params.Set("out_trade_no", orderNo)
	params.Set("name", name)
	params.Set("money", decimalAmount)
	params.Set("currency", currency)
	params.Set("notify_url", notifyURL)
	if p.Merchant != "" {
		params.Set("pid", p.Merchant)
	}
	if p.AppID != "" {
		params.Set("app_id", p.AppID)
	}

	// Sign parameters deterministically (EPay MD5 or HMAC-SHA256 for custom)
	sig := computeGatewaySignature(p, params)
	params.Set("sign", sig)
	params.Set("sign_type", signatureType(p.Type))
	return endpoint + "?" + params.Encode()
}

func signatureType(providerType string) string {
	if providerType == "epay" {
		return "MD5"
	}
	return "HMAC-SHA256"
}

func computeGatewaySignature(p *setting.PaymentProviderConfig, params url.Values) string {
	keys := make([]string, 0, len(params))
	for k := range params {
		if k == "sign" || k == "sign_type" || params.Get(k) == "" {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for i, k := range keys {
		if i > 0 {
			b.WriteByte('&')
		}
		b.WriteString(k)
		b.WriteByte('=')
		b.WriteString(params.Get(k))
	}
	if p.Type == "epay" {
		b.WriteString(p.Secret)
		sum := md5.Sum([]byte(b.String()))
		return hex.EncodeToString(sum[:])
	}
	mac := hmac.New(sha256.New, []byte(p.Secret))
	mac.Write([]byte(b.String()))
	return hex.EncodeToString(mac.Sum(nil))
}

// VerifyGatewayCallback verifies signature and fulfills an external payment order.
func VerifyGatewayCallback(c *gin.Context, providerID, orderNo string) error {
	dep := dependency.FromContext(c)
	db := dep.DBClient()
	cfg := setting.ParseVASConfig(c, dep.SettingProvider())

	var provider *setting.PaymentProviderConfig
	for i := range cfg.Payment.Providers {
		if cfg.Payment.Providers[i].ID == providerID && cfg.Payment.Providers[i].Enabled {
			provider = &cfg.Payment.Providers[i]
			break
		}
	}
	if provider == nil {
		return serializer.NewError(serializer.CodeNotFound, "Payment provider not found", nil)
	}

	// Verify signature if secret is configured
	if provider.Secret != "" {
		params := c.Request.URL.Query()
		if c.Request.Method == "POST" {
			_ = c.Request.ParseForm()
			for k, v := range c.Request.PostForm {
				if len(v) > 0 {
					params.Set(k, v[0])
				}
			}
		}
		providedSign := params.Get("sign")
		expected := computeGatewaySignature(provider, params)
		if !hmac.Equal([]byte(strings.ToLower(providedSign)), []byte(strings.ToLower(expected))) {
			return serializer.NewError(serializer.CodeNoPermissionErr, "Invalid payment callback signature", nil)
		}
	}

	ord, err := db.Order.Query().Where(order.OrderNoEQ(orderNo)).Only(c)
	if err != nil {
		return serializer.NewError(serializer.CodeNotFound, "Order not found", err)
	}
	if ord.Status == order.StatusFulfilled {
		return nil
	}

	now := time.Now()
	if err := db.Order.UpdateOneID(ord.ID).SetStatus(order.StatusPaid).SetPaidAt(now).Exec(c); err != nil {
		return serializer.NewError(serializer.CodeDBError, "Failed to mark order paid", err)
	}
	ord.Status = order.StatusPaid
	ord.PaidAt = &now

	uid := ord.UserID
	audit.Record(c, db, dep.SettingProvider(), dep.Logger(), audit.Entry{
		EventType:  audit.EventPaymentPaid,
		UserID:     &uid,
		IP:         c.ClientIP(),
		TargetID:   ord.OrderNo,
		TargetName: ord.Name,
		Details:    map[string]any{"method": providerID},
	})

	return FulfillOrder(c, dep, ord)
}

// FulfillOrder applies the purchased benefit (storage pack, group upgrade, or points) idempotently.
func FulfillOrder(ctx context.Context, dep dependency.Dep, ord *ent.Order) error {
	db := dep.DBClient()
	sp := dep.SettingProvider()
	if ord.Status == order.StatusFulfilled {
		return nil
	}
	props := ord.Props
	if props == nil {
		props = &types.OrderProps{}
	}

	var fulfillErr error
	switch ord.Type {
	case order.TypeStoragePack:
		now := time.Now()
		days := props.DurationDays
		if days <= 0 {
			days = 30
		}
		_, fulfillErr = db.StoragePack.Create().
			SetName(ord.Name).
			SetActiveTime(now).
			SetExpiredTime(now.AddDate(0, 0, days)).
			SetSize(props.StorageSize).
			SetUserID(ord.UserID).
			Save(ctx)
		if fulfillErr == nil {
			uid := ord.UserID
			audit.Record(ctx, db, sp, dep.Logger(), audit.Entry{
				EventType:  audit.EventStorageAdded,
				UserID:     &uid,
				TargetID:   ord.OrderNo,
				TargetName: ord.Name,
				Details:    map[string]any{"size": props.StorageSize, "days": days},
			})
		}
	case order.TypeGroup:
		u, err := db.User.Get(ctx, ord.UserID)
		if err != nil {
			fulfillErr = err
			break
		}
		days := props.DurationDays
		if days <= 0 {
			days = 30
		}
		baseTime := time.Now()
		if u.GroupUsers == props.TargetGroupID && u.GroupExpires != nil && u.GroupExpires.After(baseTime) {
			baseTime = *u.GroupExpires
		}
		newExp := baseTime.AddDate(0, 0, days)
		upd := db.User.UpdateOneID(u.ID).
			SetGroupUsers(props.TargetGroupID).
			SetGroupExpires(newExp)
		if u.GroupUsers != props.TargetGroupID && u.PreviousGroupID == nil {
			upd.SetPreviousGroupID(u.GroupUsers)
		}
		fulfillErr = upd.Exec(ctx)
		if fulfillErr == nil {
			uid := ord.UserID
			audit.Record(ctx, db, sp, dep.Logger(), audit.Entry{
				EventType:  audit.EventGroupChanged,
				UserID:     &uid,
				UserEmail:  u.Email,
				TargetID:   strconv.Itoa(props.TargetGroupID),
				TargetName: ord.Name,
				Details:    map[string]any{"expires": newExp},
			})
		}
	case order.TypeScore:
		pts := props.Points
		if pts <= 0 {
			pts = ord.Num
		}
		fulfillErr = db.User.UpdateOneID(ord.UserID).AddScore(pts).Exec(ctx)
		if fulfillErr == nil {
			uid := ord.UserID
			audit.Record(ctx, db, sp, dep.Logger(), audit.Entry{
				EventType:  audit.EventPointsChange,
				UserID:     &uid,
				TargetID:   ord.OrderNo,
				TargetName: ord.Name,
				Details:    map[string]any{"delta": pts, "reason": "score_recharge"},
			})
		}
	}

	uid := ord.UserID
	if fulfillErr != nil {
		props.Error = fulfillErr.Error()
		_ = db.Order.UpdateOneID(ord.ID).SetStatus(order.StatusFailed).SetProps(props).Exec(ctx)
		audit.Record(ctx, db, sp, dep.Logger(), audit.Entry{
			EventType:  audit.EventPaymentFulfillFailed,
			UserID:     &uid,
			TargetID:   ord.OrderNo,
			TargetName: ord.Name,
			Details:    map[string]any{"error": fulfillErr.Error()},
		})
		return serializer.NewError(serializer.CodeInternalSetting, "Failed to fulfill order", fulfillErr)
	}

	if err := db.Order.UpdateOneID(ord.ID).SetStatus(order.StatusFulfilled).Exec(ctx); err != nil {
		return serializer.NewError(serializer.CodeDBError, "Failed to update order status", err)
	}
	audit.Record(ctx, db, sp, dep.Logger(), audit.Entry{
		EventType:  audit.EventPaymentFulfilled,
		UserID:     &uid,
		TargetID:   ord.OrderNo,
		TargetName: ord.Name,
	})
	return nil
}

// RedeemGiftCode redeems a gift code for the authenticated user.
func RedeemGiftCode(c *gin.Context, codeStr string) (*ent.GiftCode, error) {
	dep := dependency.FromContext(c)
	db := dep.DBClient()
	sp := dep.SettingProvider()
	cfg := setting.ParseVASConfig(c, sp)
	u := inventory.UserFromContext(c)

	gc, err := db.GiftCode.Query().Where(giftcode.CodeEQ(strings.TrimSpace(codeStr))).Only(c)
	if err != nil {
		return nil, serializer.NewError(serializer.CodeNotFound, "Gift code not found", err)
	}
	if gc.Used {
		return nil, serializer.NewError(serializer.CodeParamErr, "Gift code has already been redeemed", nil)
	}
	if gc.Expires != nil && gc.Expires.Before(time.Now()) {
		return nil, serializer.NewError(serializer.CodeParamErr, "Gift code has expired", nil)
	}

	now := time.Now()
	updated, err := db.GiftCode.Update().
		Where(giftcode.IDEQ(gc.ID), giftcode.UsedEQ(false)).
		SetUsed(true).
		SetUsedBy(u.ID).
		SetUsedAt(now).
		Save(c)
	if err != nil || updated == 0 {
		return nil, serializer.NewError(serializer.CodeParamErr, "Gift code has already been redeemed", err)
	}

	props := &types.OrderProps{}
	switch gc.Type {
	case giftcode.TypeScore:
		props.Points = int(gc.Q)
	case giftcode.TypeStoragePack:
		props.StorageSize = gc.Q
		props.DurationDays = 30
		for _, p := range cfg.StorageProducts {
			if p.ID == gc.ProductID {
				props.StorageSize = p.Size
				if p.Time >= 86400 {
					props.DurationDays = int(p.Time / 86400)
				}
				break
			}
		}
	case giftcode.TypeGroup:
		props.TargetGroupID = int(gc.Q)
		props.DurationDays = 30
		for _, p := range cfg.GroupProducts {
			if p.ID == gc.ProductID {
				props.TargetGroupID = p.GroupID
				if p.Time >= 86400 {
					props.DurationDays = int(p.Time / 86400)
				}
				break
			}
		}
	}

	ord, err := db.Order.Create().
		SetOrderNo(generateOrderNo()).
		SetType(order.Type(gc.Type)).
		SetMethod("gift_code").
		SetProductID(gc.ProductID).
		SetName(fmt.Sprintf("Gift Code: %s", gc.Name)).
		SetNum(1).
		SetPrice(0).
		SetCurrency("GIFT").
		SetStatus(order.StatusPaid).
		SetPaidAt(now).
		SetUserID(u.ID).
		SetProps(props).
		Save(c)
	if err != nil {
		return nil, serializer.NewError(serializer.CodeDBError, "Failed to record gift code redemption", err)
	}
	if err := FulfillOrder(c, dep, ord); err != nil {
		return nil, err
	}

	uid := u.ID
	audit.Record(c, db, sp, dep.Logger(), audit.Entry{
		EventType:  audit.EventRedeemGiftCode,
		UserID:     &uid,
		UserEmail:  u.Email,
		IP:         c.ClientIP(),
		UserAgent:  c.Request.UserAgent(),
		TargetID:   gc.Code,
		TargetName: gc.Name,
		Details:    map[string]any{"type": gc.Type, "q": gc.Q},
	})

	gc.Used = true
	gc.UsedBy = &uid
	gc.UsedAt = &now
	return gc, nil
}

// UnlockPaidShare unlocks a paid share link by deducting points from buyer and crediting share owner.
func UnlockPaidShare(c *gin.Context, shareHashID string) (*UnlockShareResponse, error) {
	dep := dependency.FromContext(c)
	db := dep.DBClient()
	sp := dep.SettingProvider()
	cfg := setting.ParseVASConfig(c, sp)
	u := inventory.UserFromContext(c)

	shareID, err := dep.HashIDEncoder().Decode(shareHashID, hashid.ShareID)
	if err != nil {
		return nil, serializer.NewError(serializer.CodeNotFound, "Invalid share ID", err)
	}
	sh, err := db.Share.Query().Where(share.IDEQ(shareID)).WithUser().Only(c)
	if err != nil {
		return nil, serializer.NewError(serializer.CodeNotFound, "Share not found", err)
	}
	if sh.Price <= 0 {
		fresh, _ := db.User.Get(c, u.ID)
		rem := 0
		if fresh != nil {
			rem = fresh.Score
		}
		return &UnlockShareResponse{Unlocked: true, Remaining: rem}, nil
	}

	props := sh.Props
	if props == nil {
		props = &types.ShareProps{}
	}
	// Owner or already unlocked
	if (sh.Edges.User != nil && sh.Edges.User.ID == u.ID) || containsInt(props.UnlockedUsers, u.ID) {
		fresh, _ := db.User.Get(c, u.ID)
		rem := 0
		if fresh != nil {
			rem = fresh.Score
		}
		return &UnlockShareResponse{Unlocked: true, Remaining: rem}, nil
	}

	buyer, err := db.User.Get(c, u.ID)
	if err != nil {
		return nil, serializer.NewError(serializer.CodeDBError, "Failed to load user", err)
	}
	if buyer.Score < sh.Price {
		return nil, serializer.NewError(serializer.CodeInsufficientCredit, "Insufficient points to unlock this share", nil)
	}

	if err := db.User.UpdateOneID(buyer.ID).AddScore(-sh.Price).Exec(c); err != nil {
		return nil, serializer.NewError(serializer.CodeDBError, "Failed to deduct points", err)
	}
	if sh.Edges.User != nil {
		ownerCredit := (sh.Price * cfg.ShareScoreRate) / 100
		if ownerCredit > 0 {
			_ = db.User.UpdateOneID(sh.Edges.User.ID).AddScore(ownerCredit).Exec(c)
		}
	}

	props.UnlockedUsers = append(props.UnlockedUsers, buyer.ID)
	if err := db.Share.UpdateOneID(sh.ID).SetProps(props).Exec(c); err != nil {
		return nil, serializer.NewError(serializer.CodeDBError, "Failed to unlock share", err)
	}

	now := time.Now()
	_, _ = db.Order.Create().
		SetOrderNo(generateOrderNo()).
		SetType(order.TypeShare).
		SetMethod("points").
		SetProductID(shareHashID).
		SetName(fmt.Sprintf("Unlock Share #%s", shareHashID)).
		SetNum(1).
		SetPrice(int64(sh.Price)).
		SetCurrency("POINTS").
		SetStatus(order.StatusFulfilled).
		SetPaidAt(now).
		SetUserID(buyer.ID).
		SetProps(&types.OrderProps{ShareID: sh.ID}).
		Save(c)

	return &UnlockShareResponse{
		Unlocked:  true,
		Remaining: buyer.Score - sh.Price,
	}, nil
}

// ProcessExpiredMembershipsAndQuotas downgrades expired groups and purges expired audit logs.
func ProcessExpiredMembershipsAndQuotas(ctx context.Context, dep dependency.Dep) error {
	db := dep.DBClient()
	sp := dep.SettingProvider()
	now := time.Now()

	// 1. Downgrade users whose group_expires has passed
	expiredUsers, err := db.User.Query().
		Where(user.GroupExpiresLT(now)).
		All(ctx)
	if err == nil {
		for _, u := range expiredUsers {
			targetGroup := sp.DefaultGroup(ctx)
			if u.PreviousGroupID != nil && *u.PreviousGroupID > 0 {
				targetGroup = *u.PreviousGroupID
			}
			err := db.User.UpdateOneID(u.ID).
				SetGroupUsers(targetGroup).
				ClearGroupExpires().
				ClearPreviousGroupID().
				Exec(ctx)
			if err == nil {
				uid := u.ID
				audit.Record(ctx, db, sp, dep.Logger(), audit.Entry{
					EventType:  audit.EventGroupChanged,
					UserID:     &uid,
					UserEmail:  u.Email,
					TargetID:   strconv.Itoa(targetGroup),
					TargetName: "group_expired_downgrade",
				})
			}
		}
	}

	// 2. Purge audit events older than retention days
	retentionDays := sp.ProAuditLogRetentionDays(ctx)
	if retentionDays > 0 {
		cutoff := now.AddDate(0, 0, -retentionDays)
		_, _ = db.AuditEvent.Delete().Where(auditevent.CreatedAtLT(cutoff)).Exec(ctx)
	}
	return nil
}

func containsInt(list []int, target int) bool {
	for _, v := range list {
		if v == target {
			return true
		}
	}
	return false
}
