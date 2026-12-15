package setting


import (
	"context"
	"encoding/json"
)

type (
	// PaymentProviderConfig represents a single configured payment gateway.
	PaymentProviderConfig struct {
		ID        string            `json:"id"`
		Name      string            `json:"name"`
		Type      string            `json:"type"` // alipay, wechat, stripe, epay, custom
		Enabled   bool              `json:"enabled"`
		AppID     string            `json:"app_id,omitempty"`
		Merchant  string            `json:"merchant,omitempty"`
		Secret    string            `json:"secret,omitempty"`
		PublicKey string            `json:"public_key,omitempty"`
		Endpoint  string            `json:"endpoint,omitempty"`
		Extra     map[string]string `json:"extra,omitempty"`
	}

	// PaymentConfig holds global payment currency and provider configurations.
	PaymentConfig struct {
		Currency       string                  `json:"currency"`
		CurrencySymbol string                  `json:"currency_symbol"`
		CurrencyUnit   int64                   `json:"currency_unit"`
		Providers      []PaymentProviderConfig `json:"providers"`
	}

	// StorageProduct defines a purchasable storage capacity pack.
	StorageProduct struct {
		ID    string `json:"id"`
		Name  string `json:"name"`
		Size  int64  `json:"size"`  // bytes
		Time  int64  `json:"time"`  // duration in seconds
		Price int64  `json:"price"` // minor currency units
		Score int    `json:"score"` // points price (0 = disabled)
	}

	// GroupProduct defines a purchasable user group membership upgrade.
	GroupProduct struct {
		ID         string   `json:"id"`
		Name       string   `json:"name"`
		GroupID    int      `json:"group_id"`
		Time       int64    `json:"time"`  // duration in seconds
		Price      int64    `json:"price"` // minor currency units
		Score      int      `json:"score"` // points price (0 = disabled)
		Des        []string `json:"des,omitempty"`
		Highlight  bool     `json:"highlight,omitempty"`
		Chip       string   `json:"chip,omitempty"`
	}

	// VASConfig aggregates value-added service settings.
	VASConfig struct {
		Enabled         bool             `json:"enabled"`
		CreditPrice     int64            `json:"credit_price"`
		ShareScoreRate  int              `json:"share_score_rate"`
		BanBufferPeriod int64            `json:"ban_buffer_period"`
		CronNotifyUser  string           `json:"cron_notify_user"`
		Payment         PaymentConfig    `json:"payment"`
		StorageProducts []StorageProduct `json:"storage_products"`
		GroupProducts   []GroupProduct   `json:"group_products"`
	}

	// SSOProviderConfig configures OIDC / Logto / QQ third-party login.
	SSOProviderConfig struct {
		Enabled      bool   `json:"enabled"`
		Provider     string `json:"provider"` // qq, logto, oidc
		DisplayName  string `json:"display_name,omitempty"`
		Icon         string `json:"icon,omitempty"`
		ClientID     string `json:"client_id,omitempty"`
		ClientSecret string `json:"client_secret,omitempty"`
		Endpoint     string `json:"endpoint,omitempty"` // Issuer / Authorization base URL
		AuthURL      string `json:"auth_url,omitempty"`
		TokenURL     string `json:"token_url,omitempty"`
		UserInfoURL  string `json:"userinfo_url,omitempty"`
		Scopes       string `json:"scopes,omitempty"`
		DirectSignIn bool   `json:"direct_sign_in,omitempty"`
		AutoRegister bool   `json:"auto_register,omitempty"`
	}
)

// ParseVASConfig loads VAS configuration from the setting provider.
func ParseVASConfig(ctx context.Context, p Provider) *VASConfig {
	cfg := &VASConfig{
		Enabled:         p.IsProVASEnabled(ctx),
		CreditPrice:     p.ProCreditPrice(ctx),
		ShareScoreRate:  p.ProShareScoreRate(ctx),
		BanBufferPeriod: p.ProBanBufferPeriod(ctx),
		CronNotifyUser:  p.ProCronNotifyUser(ctx),
		Payment: PaymentConfig{
			Currency:       "CNY",
			CurrencySymbol: "¥",
			CurrencyUnit:   100,
			Providers:      []PaymentProviderConfig{},
		},
		StorageProducts: []StorageProduct{},
		GroupProducts:   []GroupProduct{},
	}

	if raw := p.ProPaymentRaw(ctx); raw != "" {
		_ = json.Unmarshal([]byte(raw), &cfg.Payment)
		if cfg.Payment.CurrencyUnit <= 0 {
			cfg.Payment.CurrencyUnit = 100
		}
		if cfg.Payment.Currency == "" {
			cfg.Payment.Currency = "CNY"
		}
		if cfg.Payment.CurrencySymbol == "" {
			cfg.Payment.CurrencySymbol = "¥"
		}
	}
	if raw := p.ProStorageProductsRaw(ctx); raw != "" {
		_ = json.Unmarshal([]byte(raw), &cfg.StorageProducts)
	}
	if raw := p.ProGroupProductsRaw(ctx); raw != "" {
		_ = json.Unmarshal([]byte(raw), &cfg.GroupProducts)
	}
	return cfg
}

// ParseSSOProviderConfig parses an SSO provider configuration JSON string.
func ParseSSOProviderConfig(provider string, enabled bool, raw string) *SSOProviderConfig {
	cfg := &SSOProviderConfig{
		Enabled:      enabled,
		Provider:     provider,
		AutoRegister: true,
	}
	if raw != "" {
		_ = json.Unmarshal([]byte(raw), cfg)
	}
	cfg.Enabled = enabled
	cfg.Provider = provider
	if cfg.DisplayName == "" {
		switch provider {
		case "qq":
			cfg.DisplayName = "QQ"
		case "logto":
			cfg.DisplayName = "Logto"
		case "oidc":
			cfg.DisplayName = "OIDC"
		default:
			cfg.DisplayName = provider
		}
	}
	if cfg.Scopes == "" && (provider == "oidc" || provider == "logto") {
		cfg.Scopes = "openid profile email"
	}
	return cfg
}

// ParseAuditLogEvents parses the enabled audit log event type IDs.
func ParseAuditLogEvents(raw string) map[int]bool {
	res := make(map[int]bool)
	if raw == "" {
		return res
	}
	var ids []int
	if err := json.Unmarshal([]byte(raw), &ids); err == nil {
		for _, id := range ids {
			res[id] = true
		}
	}
	return res
}

const CronTypeNotifyUser CronType = "cron_notify_user"
