package user

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/cloudreve/Cloudreve/v4/application/dependency"
	"github.com/cloudreve/Cloudreve/v4/ent"
	"github.com/cloudreve/Cloudreve/v4/ent/thirdpartyauth"
	"github.com/cloudreve/Cloudreve/v4/inventory"
	"github.com/cloudreve/Cloudreve/v4/pkg/audit"
	"github.com/cloudreve/Cloudreve/v4/pkg/serializer"
	"github.com/cloudreve/Cloudreve/v4/pkg/setting"
	"github.com/gin-gonic/gin"
)

type (
	PublicSSOProvider struct {
		Provider     string `json:"provider"`
		DisplayName  string `json:"display_name"`
		Icon         string `json:"icon,omitempty"`
		DirectSignIn bool   `json:"direct_sign_in"`
	}

	SSOPrepareResponse struct {
		URL   string `json:"url"`
		State string `json:"state"`
	}

	SSOCallbackRequest struct {
		Code  string `json:"code" binding:"required"`
		State string `json:"state" binding:"required"`
	}

	SSOCallbackResponse struct {
		Action      string              `json:"action"` // login, bound
		Provider    string              `json:"provider"`
		DisplayName string              `json:"display_name,omitempty"`
		User        *ent.User           `json:"user,omitempty"`
	}
)

const ssoStateCachePrefix = "sso_state_"

// GetEnabledSSOProviders returns all enabled third-party SSO providers for the login page.
func GetEnabledSSOProviders(c *gin.Context) []PublicSSOProvider {
	dep := dependency.FromContext(c)
	sp := dep.SettingProvider()
	providers := make([]PublicSSOProvider, 0, 3)

	if sp.ProQQLoginEnabled(c) {
		cfg := setting.ParseSSOProviderConfig("qq", true, sp.ProQQLoginConfigRaw(c))
		providers = append(providers, PublicSSOProvider{
			Provider:     "qq",
			DisplayName:  cfg.DisplayName,
			Icon:         cfg.Icon,
			DirectSignIn: cfg.DirectSignIn,
		})
	}
	if sp.ProLogtoEnabled(c) {
		cfg := setting.ParseSSOProviderConfig("logto", true, sp.ProLogtoConfigRaw(c))
		providers = append(providers, PublicSSOProvider{
			Provider:     "logto",
			DisplayName:  cfg.DisplayName,
			Icon:         cfg.Icon,
			DirectSignIn: cfg.DirectSignIn,
		})
	}
	if sp.ProOIDCEnabled(c) {
		cfg := setting.ParseSSOProviderConfig("oidc", true, sp.ProOIDCConfigRaw(c))
		providers = append(providers, PublicSSOProvider{
			Provider:     "oidc",
			DisplayName:  cfg.DisplayName,
			Icon:         cfg.Icon,
			DirectSignIn: cfg.DirectSignIn,
		})
	}
	return providers
}

func getSSOConfig(c *gin.Context, provider string) (*setting.SSOProviderConfig, error) {
	sp := dependency.FromContext(c).SettingProvider()
	switch provider {
	case "qq":
		if !sp.ProQQLoginEnabled(c) {
			return nil, serializer.NewError(serializer.CodeFeatureNotEnabled, "QQ Connect is not enabled", nil)
		}
		return setting.ParseSSOProviderConfig("qq", true, sp.ProQQLoginConfigRaw(c)), nil
	case "logto":
		if !sp.ProLogtoEnabled(c) {
			return nil, serializer.NewError(serializer.CodeFeatureNotEnabled, "Logto SSO is not enabled", nil)
		}
		return setting.ParseSSOProviderConfig("logto", true, sp.ProLogtoConfigRaw(c)), nil
	case "oidc":
		if !sp.ProOIDCEnabled(c) {
			return nil, serializer.NewError(serializer.CodeFeatureNotEnabled, "OIDC SSO is not enabled", nil)
		}
		return setting.ParseSSOProviderConfig("oidc", true, sp.ProOIDCConfigRaw(c)), nil
	default:
		return nil, serializer.NewError(serializer.CodeParamErr, "Unsupported SSO provider", nil)
	}
}

// PrepareSSO generates a CSRF-protected OAuth2/OIDC authorize URL for the chosen provider.
func PrepareSSO(c *gin.Context, provider string) (*SSOPrepareResponse, error) {
	dep := dependency.FromContext(c)
	cfg, err := getSSOConfig(c, provider)
	if err != nil {
		return nil, err
	}

	rawState := make([]byte, 16)
	_, _ = rand.Read(rawState)
	state := hex.EncodeToString(rawState)
	if err := dep.KV().Set(ssoStateCachePrefix+state, provider, 600); err != nil {
		return nil, serializer.NewError(serializer.CodeInternalSetting, "Failed to save SSO state", err)
	}

	siteURL := strings.TrimRight(dep.SettingProvider().SiteURL(c).String(), "/")
	redirectURI := fmt.Sprintf("%s/session/sso/callback/%s", siteURL, provider)

	authURL := cfg.AuthURL
	if authURL == "" {
		switch provider {
		case "qq":
			authURL = "https://graph.qq.com/oauth2.0/authorize"
		case "logto":
			authURL = strings.TrimRight(cfg.Endpoint, "/") + "/oidc/auth"
		case "oidc":
			authURL = strings.TrimRight(cfg.Endpoint, "/") + "/authorize"
		}
	}

	q := url.Values{}
	q.Set("response_type", "code")
	q.Set("client_id", cfg.ClientID)
	q.Set("redirect_uri", redirectURI)
	q.Set("state", state)
	if cfg.Scopes != "" {
		q.Set("scope", cfg.Scopes)
	} else if provider == "qq" {
		q.Set("scope", "get_user_info")
	}

	return &SSOPrepareResponse{
		URL:   authURL + "?" + q.Encode(),
		State: state,
	}, nil
}

type ssoUserInfo struct {
	OpenID      string
	Email       string
	DisplayName string
	Avatar      string
}

func exchangeSSOCode(cfg *setting.SSOProviderConfig, code, redirectURI string) (*ssoUserInfo, error) {
	tokenURL := cfg.TokenURL
	userInfoURL := cfg.UserInfoURL
	if tokenURL == "" {
		switch cfg.Provider {
		case "qq":
			tokenURL = "https://graph.qq.com/oauth2.0/token"
		case "logto":
			tokenURL = strings.TrimRight(cfg.Endpoint, "/") + "/oidc/token"
		case "oidc":
			tokenURL = strings.TrimRight(cfg.Endpoint, "/") + "/token"
		}
	}
	if userInfoURL == "" {
		switch cfg.Provider {
		case "qq":
			userInfoURL = "https://graph.qq.com/oauth2.0/me?fmt=json"
		case "logto":
			userInfoURL = strings.TrimRight(cfg.Endpoint, "/") + "/oidc/me"
		case "oidc":
			userInfoURL = strings.TrimRight(cfg.Endpoint, "/") + "/userinfo"
		}
	}

	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("redirect_uri", redirectURI)
	form.Set("client_id", cfg.ClientID)
	form.Set("client_secret", cfg.ClientSecret)

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.PostForm(tokenURL, form)
	if err != nil {
		return nil, fmt.Errorf("token exchange failed: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))

	var tokenData map[string]any
	if err := json.Unmarshal(body, &tokenData); err != nil {
		// Fallback for URL-encoded response (QQ legacy)
		vals, _ := url.ParseQuery(string(body))
		tokenData = map[string]any{"access_token": vals.Get("access_token")}
	}
	accessToken, _ := tokenData["access_token"].(string)
	if accessToken == "" {
		return nil, fmt.Errorf("missing access_token from SSO provider")
	}

	req, err := http.NewRequest(http.MethodGet, userInfoURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	if cfg.Provider == "qq" {
		u, _ := url.Parse(userInfoURL)
		q := u.Query()
		q.Set("access_token", accessToken)
		u.RawQuery = q.Encode()
		req.URL = u
	}

	uResp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("userinfo request failed: %w", err)
	}
	defer uResp.Body.Close()
	uBody, _ := io.ReadAll(io.LimitReader(uResp.Body, 1<<20))

	var claims map[string]any
	if err := json.Unmarshal(uBody, &claims); err != nil {
		return nil, fmt.Errorf("failed to parse userinfo JSON: %w", err)
	}

	info := &ssoUserInfo{}
	for _, k := range []string{"sub", "openid", "id"} {
		if v, ok := claims[k].(string); ok && v != "" {
			info.OpenID = v
			break
		}
	}
	if info.OpenID == "" {
		return nil, fmt.Errorf("SSO provider did not return subject/openid")
	}
	info.Email, _ = claims["email"].(string)
	for _, k := range []string{"name", "preferred_username", "nickname", "username"} {
		if v, ok := claims[k].(string); ok && v != "" {
			info.DisplayName = v
			break
		}
	}
	if info.DisplayName == "" {
		info.DisplayName = info.OpenID
	}
	for _, k := range []string{"picture", "avatar"} {
		if v, ok := claims[k].(string); ok && v != "" {
			info.Avatar = v
			break
		}
	}
	return info, nil
}

// CallbackSSO completes OAuth2/OIDC sign-in or links an identity to the current user.
func CallbackSSO(c *gin.Context, provider string, req *SSOCallbackRequest) (*SSOCallbackResponse, error) {
	dep := dependency.FromContext(c)
	db := dep.DBClient()
	sp := dep.SettingProvider()

	cachedProvider, ok := dep.KV().Get(ssoStateCachePrefix + req.State)
	if !ok || cachedProvider != provider {
		return nil, serializer.NewError(serializer.CodeParamErr, "Invalid or expired SSO state", nil)
	}
	_ = dep.KV().Delete(ssoStateCachePrefix, req.State)

	cfg, err := getSSOConfig(c, provider)
	if err != nil {
		return nil, err
	}

	siteURL := strings.TrimRight(sp.SiteURL(c).String(), "/")
	redirectURI := fmt.Sprintf("%s/session/sso/callback/%s", siteURL, provider)
	info, err := exchangeSSOCode(cfg, req.Code, redirectURI)
	if err != nil {
		return nil, serializer.NewError(serializer.CodeInternalSetting, "SSO authentication failed", err)
	}

	// Case 1: User is already signed in -> link account
	if curUser := inventory.UserFromContext(c); curUser != nil && !inventory.IsAnonymousUser(curUser) {
		exists, _ := db.ThirdPartyAuth.Query().
			Where(thirdpartyauth.ProviderEQ(provider), thirdpartyauth.OpenIDEQ(info.OpenID)).
			Only(c)
		if exists != nil && exists.UserID != curUser.ID {
			return nil, serializer.NewError(serializer.CodeParamErr, "This third-party account is already linked to another user", nil)
		}
		if exists == nil {
			_, err = db.ThirdPartyAuth.Create().
				SetProvider(provider).
				SetOpenID(info.OpenID).
				SetDisplayName(info.DisplayName).
				SetAvatar(info.Avatar).
				SetUserID(curUser.ID).
				Save(c)
			if err != nil {
				return nil, serializer.NewError(serializer.CodeDBError, "Failed to link SSO account", err)
			}
		}
		uid := curUser.ID
		audit.Record(c, db, sp, dep.Logger(), audit.Entry{
			EventType:  audit.EventLinkAccount,
			UserID:     &uid,
			UserEmail:  curUser.Email,
			IP:         c.ClientIP(),
			UserAgent:  c.Request.UserAgent(),
			TargetID:   provider,
			TargetName: info.DisplayName,
		})
		return &SSOCallbackResponse{Action: "bound", Provider: provider, DisplayName: info.DisplayName}, nil
	}

	// Case 2: Existing linked identity -> login
	link, err := db.ThirdPartyAuth.Query().
		Where(thirdpartyauth.ProviderEQ(provider), thirdpartyauth.OpenIDEQ(info.OpenID)).
		WithUser().
		Only(c)
	if err == nil && link.Edges.User != nil {
		u := link.Edges.User
		uid := u.ID
		audit.Record(c, db, sp, dep.Logger(), audit.Entry{
			EventType:  audit.EventUserLogin,
			UserID:     &uid,
			UserEmail:  u.Email,
			IP:         c.ClientIP(),
			UserAgent:  c.Request.UserAgent(),
			TargetID:   provider,
			TargetName: "sso_login",
		})
		return &SSOCallbackResponse{Action: "login", Provider: provider, DisplayName: info.DisplayName, User: u}, nil
	}

	// Case 3: Auto-register new user if allowed
	if !cfg.AutoRegister {
		return nil, serializer.NewError(serializer.CodeUserNotFound, "No Cloudreve account is linked to this SSO identity", nil)
	}
	email := strings.ToLower(strings.TrimSpace(info.Email))
	if email == "" {
		email = fmt.Sprintf("%s_%s@sso.local", provider, info.OpenID)
	}
	userClient := dep.UserClient()
	newUser, err := userClient.Create(c, &inventory.NewUserArgs{
		Email:         email,
		Nick:          info.DisplayName,
		PlainPassword: "",
		Status:        "active",
		GroupID:       sp.DefaultGroup(c),
	})
	if err != nil {
		return nil, serializer.NewError(serializer.CodeDBError, "Failed to auto-register SSO user", err)
	}
	_, _ = db.ThirdPartyAuth.Create().
		SetProvider(provider).
		SetOpenID(info.OpenID).
		SetDisplayName(info.DisplayName).
		SetAvatar(info.Avatar).
		SetUserID(newUser.ID).
		Save(c)

	uid := newUser.ID
	audit.Record(c, db, sp, dep.Logger(), audit.Entry{
		EventType:  audit.EventUserSignup,
		UserID:     &uid,
		UserEmail:  newUser.Email,
		IP:         c.ClientIP(),
		UserAgent:  c.Request.UserAgent(),
		TargetID:   provider,
		TargetName: "sso_signup",
	})
	return &SSOCallbackResponse{Action: "login", Provider: provider, DisplayName: info.DisplayName, User: newUser}, nil
}

// ListMySSO returns all linked SSO identities for the authenticated user.
func ListMySSO(c *gin.Context) ([]*ent.ThirdPartyAuth, error) {
	dep := dependency.FromContext(c)
	u := inventory.UserFromContext(c)
	items, err := dep.DBClient().ThirdPartyAuth.Query().
		Where(thirdpartyauth.UserIDEQ(u.ID)).
		All(c)
	if err != nil {
		return nil, serializer.NewError(serializer.CodeDBError, "Failed to list SSO accounts", err)
	}
	return items, nil
}

// UnbindSSO unlinks a third-party SSO identity from the authenticated user.
func UnbindSSO(c *gin.Context, provider string) error {
	dep := dependency.FromContext(c)
	db := dep.DBClient()
	u := inventory.UserFromContext(c)
	_, err := db.ThirdPartyAuth.Delete().
		Where(thirdpartyauth.UserIDEQ(u.ID), thirdpartyauth.ProviderEQ(provider)).
		Exec(c)
	if err != nil {
		return serializer.NewError(serializer.CodeDBError, "Failed to unlink SSO account", err)
	}
	uid := u.ID
	audit.Record(c, db, dep.SettingProvider(), dep.Logger(), audit.Entry{
		EventType:  audit.EventUnlinkAccount,
		UserID:     &uid,
		UserEmail:  u.Email,
		IP:         c.ClientIP(),
		UserAgent:  c.Request.UserAgent(),
		TargetID:   provider,
	})
	return nil
}
