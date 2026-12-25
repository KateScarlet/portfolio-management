package handlers

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"log/slog"
	"strings"
	"uuid"

	"portfolio-management/db"
	"portfolio-management/models"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/protocol/consts"
	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
	"gorm.io/gorm"
)

func getProvider(ctx context.Context, oidcCfg db.OIDCConfig) (*oidc.Provider, error) {
	return oidc.NewProvider(ctx, oidcCfg.Issuer)
}

func newOAuth2Config(ctx context.Context, oidcCfg db.OIDCConfig) (*oauth2.Config, error) {
	provider, err := getProvider(ctx, oidcCfg)
	if err != nil {
		return nil, err
	}
	return &oauth2.Config{
		ClientID:     oidcCfg.ClientID,
		ClientSecret: oidcCfg.ClientSecret,
		RedirectURL:  oidcCfg.RedirectURL,
		Scopes:       []string{oidc.ScopeOpenID, "profile", "email"},
		Endpoint:     provider.Endpoint(),
	}, nil
}

func oidcIdentityKey(issuer, sub string) string {
	normIssuer := strings.TrimRight(strings.TrimSpace(issuer), "/")
	sum := sha256.Sum256([]byte(normIssuer + "\x00" + strings.TrimSpace(sub)))
	return "iss:" + hex.EncodeToString(sum[:])
}

func OIDCLogin(cfg *db.Config) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		oidcCfg := cfg.GetOIDC()
		if !oidcCfg.Enabled {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "SSO未启用"})
			return
		}

		state, err := generateState()
		if err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": "生成状态失败"})
			return
		}
		nonce, err := generateState()
		if err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": "生成随机串失败"})
			return
		}
		codeVerifier := oauth2.GenerateVerifier()

		oauth2Config, err := newOAuth2Config(ctx, oidcCfg)
		if err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": "连接OIDC Provider失败"})
			return
		}
		setAuthCookie(c, "oidc_state", state, 600, cfg)
		setAuthCookie(c, "oidc_nonce", nonce, 600, cfg)
		setAuthCookie(c, "oidc_verifier", codeVerifier, 600, cfg)

		authURL := oauth2Config.AuthCodeURL(
			state,
			oidc.Nonce(nonce),
			oauth2.S256ChallengeOption(codeVerifier),
		)
		c.Redirect(consts.StatusFound, []byte(authURL))
	}
}

func OIDCCallback(gormDB *gorm.DB, cfg *db.Config) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		oidcCfg := cfg.GetOIDC()
		if !oidcCfg.Enabled {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "SSO未启用"})
			return
		}

		state := string(c.Cookie("oidc_state"))
		nonce := string(c.Cookie("oidc_nonce"))
		codeVerifier := string(c.Cookie("oidc_verifier"))
		setAuthCookie(c, "oidc_state", "", -1, cfg)
		setAuthCookie(c, "oidc_nonce", "", -1, cfg)
		setAuthCookie(c, "oidc_verifier", "", -1, cfg)

		queryState := c.Query("state")
		if state == "" || subtle.ConstantTimeCompare([]byte(state), []byte(queryState)) != 1 {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "state参数无效"})
			return
		}
		if nonce == "" || codeVerifier == "" {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "登录会话已过期，请重试"})
			return
		}

		code := c.Query("code")
		if code == "" {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "缺少授权码"})
			return
		}

		oauth2Config, err := newOAuth2Config(ctx, oidcCfg)
		if err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": "连接OIDC Provider失败"})
			return
		}
		token, err := oauth2Config.Exchange(ctx, code, oauth2.VerifierOption(codeVerifier))
		if err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": "换取token失败"})
			return
		}

		provider, err := getProvider(ctx, oidcCfg)
		if err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": "连接OIDC Provider失败"})
			return
		}

		oidcConfig := &oidc.Config{
			ClientID: oidcCfg.ClientID,
		}
		verifier := provider.Verifier(oidcConfig)
		rawIDToken, ok := token.Extra("id_token").(string)
		if !ok {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": "缺少id_token"})
			return
		}

		idToken, err := verifier.Verify(ctx, rawIDToken)
		if err != nil {
			c.JSON(consts.StatusUnauthorized, map[string]string{"error": "验证id_token失败"})
			return
		}
		if subtle.ConstantTimeCompare([]byte(idToken.Nonce), []byte(nonce)) != 1 {
			c.JSON(consts.StatusUnauthorized, map[string]string{"error": "ID Token nonce 校验失败"})
			return
		}

		var claims struct {
			Sub           string `json:"sub"`
			Name          string `json:"name"`
			Email         string `json:"email"`
			PreferredUser string `json:"preferred_username"`
		}
		if err := idToken.Claims(&claims); err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": "解析用户信息失败"})
			return
		}

		sub := strings.TrimSpace(claims.Sub)
		issuer := strings.TrimRight(strings.TrimSpace(idToken.Issuer), "/")
		if sub == "" || issuer == "" {
			c.JSON(consts.StatusUnauthorized, map[string]string{"error": "ID Token 缺少 iss 或 sub 声明"})
			return
		}
		ssoKey := oidcIdentityKey(issuer, sub)
		username := claims.PreferredUser
		if username == "" {
			username = claims.Email
		}
		if username == "" {
			username = claims.Name
		}
		if username == "" {
			username = sub
		}

		var user models.User
		err = gormDB.Where("sso_provider = ? AND sso_id = ?", "oidc", ssoKey).First(&user).Error
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			user = models.User{
				ID:          uuid.New(),
				Username:    username,
				Password:    "",
				Role:        "user",
				SSOProvider: "oidc",
				SSOId:       ssoKey,
			}
			txErr := gormDB.Transaction(func(tx *gorm.DB) error {
				if err := tx.Create(&user).Error; err != nil {
					slog.Error("failed to create OIDC user", "error", err)
					if isDuplicateKeyError(err) {
						return &httpError{status: consts.StatusConflict, msg: "创建用户失败，用户名 '" + username + "' 已被占用"}
					}
					return &httpError{status: consts.StatusInternalServerError, msg: "创建用户失败"}
				}
				if err := ensureDefaultPortfolioTx(tx, user.ID); err != nil {
					slog.Error("failed to create default portfolio for OIDC user", "error", err, "userId", user.ID)
					return &httpError{status: consts.StatusInternalServerError, msg: "创建默认组合失败"}
				}
				if err := ensureDefaultAccountTx(tx, user.ID); err != nil {
					slog.Error("failed to create default account for OIDC user", "error", err, "userId", user.ID)
					return &httpError{status: consts.StatusInternalServerError, msg: "创建默认账户失败"}
				}
				return nil
			})
			if txErr != nil {
				if he, ok := errors.AsType[*httpError](txErr); ok {
					c.JSON(he.status, map[string]string{"error": he.msg})
				} else {
					c.JSON(consts.StatusInternalServerError, map[string]string{"error": "创建用户失败"})
				}
				return
			}
		case err != nil:
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": "查询用户失败"})
			return
		case user.Username != username:
			if err := gormDB.Model(&user).Update("username", username).Error; err != nil {
				slog.Error("failed to update OIDC username", "error", err, "userId", user.ID)
			} else {
				user.Username = username
			}
		}

		tokenStr, err := generateToken(&user)
		if err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": "生成token失败"})
			return
		}

		setAuthCookie(c, "auth_token", tokenStr, cookieMaxAge, cfg)
		c.Redirect(consts.StatusFound, []byte("/"))
	}
}

func OIDCStatus(cfg *db.Config) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		oidcCfg := cfg.GetOIDC()
		c.JSON(consts.StatusOK, map[string]bool{"enabled": oidcCfg.Enabled})
	}
}

func GetOIDCConfig(cfg *db.Config) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		oidcCfg := cfg.GetOIDC()
		c.JSON(consts.StatusOK, map[string]any{
			"enabled":         oidcCfg.Enabled,
			"issuer":          oidcCfg.Issuer,
			"clientID":        oidcCfg.ClientID,
			"clientSecret":    "",
			"hasClientSecret": oidcCfg.ClientSecret != "",
			"redirectURL":     oidcCfg.RedirectURL,
		})
	}
}

func UpdateOIDCConfig(cfg *db.Config) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		var body struct {
			Enabled      *bool   `json:"enabled"`
			Issuer       *string `json:"issuer"`
			ClientID     *string `json:"clientID"`
			ClientSecret *string `json:"clientSecret"` //nolint:gosec // Request body field
			RedirectURL  *string `json:"redirectURL"`
		}
		if err := c.BindAndValidate(&body); err != nil {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}

		updated, err := cfg.UpdateOIDC(func(oidcCfg *db.OIDCConfig) {
			if body.Enabled != nil {
				oidcCfg.Enabled = *body.Enabled
			}
			if body.Issuer != nil {
				oidcCfg.Issuer = *body.Issuer
			}
			if body.ClientID != nil {
				oidcCfg.ClientID = *body.ClientID
			}
			if body.ClientSecret != nil && strings.TrimSpace(*body.ClientSecret) != "" {
				oidcCfg.ClientSecret = *body.ClientSecret
			}
			if body.RedirectURL != nil {
				oidcCfg.RedirectURL = *body.RedirectURL
			}
		})
		if err != nil {
			slog.Error("failed to save OIDC config", "error", err)
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": "保存配置失败"})
			return
		}

		c.JSON(consts.StatusOK, map[string]any{
			"enabled":         updated.Enabled,
			"issuer":          updated.Issuer,
			"clientID":        updated.ClientID,
			"clientSecret":    "",
			"hasClientSecret": updated.ClientSecret != "",
			"redirectURL":     updated.RedirectURL,
		})
	}
}

func generateState() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func GetWebAuthnConfig(cfg *db.Config) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		webAuthnCfg := cfg.GetWebAuthn()
		rpOrigins := webAuthnCfg.RPOrigins
		if rpOrigins == nil {
			rpOrigins = []string{}
		}
		c.JSON(consts.StatusOK, map[string]any{
			"enabled":   webAuthnCfg.Enabled,
			"rpid":      webAuthnCfg.RPID,
			"rpOrigins": rpOrigins,
		})
	}
}

func UpdateWebAuthnConfig(cfg *db.Config) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		var body struct {
			Enabled   *bool     `json:"enabled"`
			RPID      *string   `json:"rpid"`
			RPOrigins *[]string `json:"rpOrigins"`
		}
		if err := c.BindAndValidate(&body); err != nil {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}

		updated, err := cfg.UpdateWebAuthn(func(webAuthnCfg *db.WebAuthnConfig) {
			if body.Enabled != nil {
				webAuthnCfg.Enabled = *body.Enabled
			}
			if body.RPID != nil {
				webAuthnCfg.RPID = *body.RPID
			}
			if body.RPOrigins != nil {
				webAuthnCfg.RPOrigins = *body.RPOrigins
			}
		})
		if err != nil {
			slog.Error("failed to save WebAuthn config", "error", err)
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": "保存配置失败"})
			return
		}

		rpOrigins := updated.RPOrigins
		if rpOrigins == nil {
			rpOrigins = []string{}
		}
		c.JSON(consts.StatusOK, map[string]any{
			"enabled":   updated.Enabled,
			"rpid":      updated.RPID,
			"rpOrigins": rpOrigins,
		})
	}
}
