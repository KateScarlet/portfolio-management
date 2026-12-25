package handlers

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json/v2"
	"fmt"
	"log/slog"
	"math"
	"time"
	"uuid"

	"portfolio-management/db"
	"portfolio-management/middleware"
	"portfolio-management/models"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/protocol/consts"
	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type webauthnRegisterSession struct {
	UserID      uuid.UUID
	SessionData *webauthn.SessionData
	CredName    string
}

func saveSession(database *gorm.DB, id string, data any) error {
	jsonData, err := json.Marshal(data)
	if err != nil {
		slog.Error("failed to marshal webauthn session", "error", err)
		return err
	}
	if err := database.Where("expires_at < ?", time.Now()).Delete(&models.WebAuthnSession{}).Error; err != nil {
		slog.Warn("failed to cleanup expired webauthn sessions", "error", err)
	}
	session := models.WebAuthnSession{
		ID:        id,
		Data:      string(jsonData),
		ExpiresAt: time.Now().Add(5 * time.Minute),
	}
	return database.Where("id = ?", id).Assign(session).FirstOrCreate(&session).Error
}

// consumeSession atomically loads and deletes a WebAuthn challenge session so
// concurrent requests cannot replay the same registration or login challenge.
func consumeSession(database *gorm.DB, id string) any {
	var session models.WebAuthnSession
	err := database.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).First(&session).Error; err != nil {
			return err
		}
		res := tx.Where("id = ?", id).Delete(&models.WebAuthnSession{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return nil
	})
	if err != nil {
		return nil
	}
	if time.Now().After(session.ExpiresAt) {
		return nil
	}

	var regSession webauthnRegisterSession
	if err := json.Unmarshal([]byte(session.Data), &regSession); err == nil && regSession.SessionData != nil {
		return &regSession
	}

	var sessionData webauthn.SessionData
	if err := json.Unmarshal([]byte(session.Data), &sessionData); err == nil && sessionData.Challenge != "" {
		return &sessionData
	}

	slog.Warn("webauthn session data unmarshal failed")
	return nil
}

func generateSessionID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func uuidFromBytes(value []byte) (uuid.UUID, error) {
	if len(value) != 16 {
		return uuid.Nil(), fmt.Errorf("invalid UUID length: %d", len(value))
	}

	var result uuid.UUID
	copy(result[:], value)
	return result, nil
}

type webauthnUser struct {
	id          []byte
	name        string
	displayName string
	credentials []webauthn.Credential
}

func (u *webauthnUser) WebAuthnID() []byte                         { return u.id }
func (u *webauthnUser) WebAuthnName() string                       { return u.name }
func (u *webauthnUser) WebAuthnDisplayName() string                { return u.displayName }
func (u *webauthnUser) WebAuthnCredentials() []webauthn.Credential { return u.credentials }

func loadUserCredentials(gormDB *gorm.DB, userID uuid.UUID) []webauthn.Credential {
	var creds []models.WebAuthnCredential
	gormDB.Where("user_id = ?", userID).Find(&creds)
	result := make([]webauthn.Credential, len(creds))
	for i := range creds {
		c := &creds[i]
		result[i] = webauthn.Credential{
			ID:        c.CredentialID,
			PublicKey: c.PublicKey,
			Flags:     webauthn.CredentialFlagsFromMsgpByte(c.Flags),
			Authenticator: webauthn.Authenticator{
				SignCount: uint32(min(c.SignCount, math.MaxUint32)), //nolint:gosec // G115: min ensures value fits in uint32
			},
		}
	}
	return result
}

func loadUserByID(gormDB *gorm.DB, id uuid.UUID) (*models.User, error) {
	var user models.User
	err := gormDB.Where("id = ?", id).First(&user).Error
	return &user, err
}

func loadWebAuthnUser(gormDB *gorm.DB, userHandle []byte) (*webauthnUser, error) {
	userID, err := uuidFromBytes(userHandle)
	if err != nil {
		return nil, err
	}
	user, err := loadUserByID(gormDB, userID)
	if err != nil {
		return nil, err
	}
	creds := loadUserCredentials(gormDB, user.ID)
	return &webauthnUser{
		id:          user.ID[:],
		name:        user.Username,
		displayName: user.Username,
		credentials: creds,
	}, nil
}

func newWebAuthnInstance(webAuthnCfg db.WebAuthnConfig) (*webauthn.WebAuthn, error) {
	slog.Info("creating webauthn instance", "rpid", webAuthnCfg.RPID, "rpOrigins", webAuthnCfg.RPOrigins)
	return webauthn.New(&webauthn.Config{
		RPDisplayName: "Portfolio Management",
		RPID:          webAuthnCfg.RPID,
		RPOrigins:     webAuthnCfg.RPOrigins,
	})
}

func WebAuthnStatus(cfg *db.Config) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		webAuthnCfg := cfg.GetWebAuthn()
		c.JSON(consts.StatusOK, map[string]bool{"enabled": webAuthnCfg.Enabled})
	}
}

func WebAuthnRegisterStart(gormDB *gorm.DB, cfg *db.Config) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		claims := middleware.GetUser(c)
		if claims == nil {
			c.JSON(consts.StatusUnauthorized, map[string]string{"error": "未登录"})
			return
		}

		webAuthnCfg := cfg.GetWebAuthn()
		if !webAuthnCfg.Enabled || webAuthnCfg.RPID == "" {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "WebAuthn未启用"})
			return
		}

		w, err := newWebAuthnInstance(webAuthnCfg)
		if err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": "初始化WebAuthn失败"})
			return
		}

		user, err := loadUserByID(gormDB, claims.UserID)
		if err != nil {
			c.JSON(consts.StatusNotFound, map[string]string{"error": "用户不存在"})
			return
		}

		existingCreds := loadUserCredentials(gormDB, user.ID)
		webUser := &webauthnUser{
			id:          user.ID[:],
			name:        user.Username,
			displayName: user.Username,
			credentials: existingCreds,
		}

		body, _ := c.Body()
		var reqBody struct {
			Name string `json:"name"`
		}
		if body != nil {
			_ = json.Unmarshal(body, &reqBody)
		}

		sessionID, err := generateSessionID()
		if err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": "生成会话ID失败"})
			return
		}
		credentialOptions, sessionData, err := w.BeginRegistration(webUser,
			webauthn.WithResidentKeyRequirement(protocol.ResidentKeyRequirementPreferred),
			webauthn.WithExclusions(webauthn.Credentials(existingCreds).CredentialDescriptors()),
		)
		if err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": "开始注册失败"})
			return
		}

		if err := saveSession(gormDB, sessionID, &webauthnRegisterSession{
			UserID:      user.ID,
			SessionData: sessionData,
			CredName:    reqBody.Name,
		}); err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": "保存注册会话失败"})
			return
		}

		setAuthCookie(c, "webauthn_session", sessionID, 300, cfg)

		creation := credentialOptions.Response
		c.JSON(consts.StatusOK, map[string]any{
			"challenge":              base64.RawURLEncoding.EncodeToString(creation.Challenge),
			"rp":                     creation.RelyingParty,
			"user":                   creation.User,
			"pubKeyCredParams":       creation.Parameters,
			"timeout":                creation.Timeout,
			"attestation":            creation.Attestation,
			"excludeCredentials":     creation.CredentialExcludeList,
			"authenticatorSelection": creation.AuthenticatorSelection,
			"extensions":             creation.Extensions,
		})
	}
}

func WebAuthnRegisterFinish(gormDB *gorm.DB, cfg *db.Config) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		claims := middleware.GetUser(c)
		if claims == nil {
			c.JSON(consts.StatusUnauthorized, map[string]string{"error": "未登录"})
			return
		}

		webAuthnCfg := cfg.GetWebAuthn()
		if !webAuthnCfg.Enabled || webAuthnCfg.RPID == "" {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "WebAuthn未启用"})
			return
		}

		sessionID := string(c.Cookie("webauthn_session"))
		setAuthCookie(c, "webauthn_session", "", -1, cfg)
		if sessionID == "" {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "会话无效"})
			return
		}

		sessionRaw := consumeSession(gormDB, sessionID)
		if sessionRaw == nil {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "会话已过期"})
			return
		}
		regSession, ok := sessionRaw.(*webauthnRegisterSession)
		if !ok {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "会话类型错误"})
			return
		}
		if (regSession.UserID != uuid.Nil() && regSession.UserID != claims.UserID) ||
			!bytes.Equal(regSession.SessionData.UserID, claims.UserID[:]) {
			c.JSON(consts.StatusForbidden, map[string]string{"error": "注册会话与当前登录用户不匹配"})
			return
		}

		w, err := newWebAuthnInstance(webAuthnCfg)
		if err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": "初始化WebAuthn失败"})
			return
		}

		user, err := loadUserByID(gormDB, claims.UserID)
		if err != nil {
			c.JSON(consts.StatusNotFound, map[string]string{"error": "用户不存在"})
			return
		}

		existingCreds := loadUserCredentials(gormDB, user.ID)
		webUser := &webauthnUser{
			id:          user.ID[:],
			name:        user.Username,
			displayName: user.Username,
			credentials: existingCreds,
		}

		body, err := c.Body()
		if err != nil {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "读取请求体失败"})
			return
		}

		parsedCreation, err := protocol.ParseCredentialCreationResponseBytes(body)
		if err != nil {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "解析注册响应失败: " + err.Error()})
			return
		}

		slog.Info("webauthn parsed creation", "raw_id_len", len(parsedCreation.RawID), "origin", parsedCreation.Response.CollectedClientData.Origin)

		credential, err := w.CreateCredential(webUser, *regSession.SessionData, parsedCreation)
		if err != nil {
			slog.Error("webauthn register validation failed", "error", err, "rpID", webAuthnCfg.RPID, "rpOrigins", webAuthnCfg.RPOrigins)
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "注册验证失败: " + err.Error()})
			return
		}

		credName := regSession.CredName
		if credName == "" {
			credName = time.Now().Format("2006-01-02 15:04")
		}

		newCred := models.WebAuthnCredential{
			ID:           uuid.New(),
			UserID:       user.ID,
			Name:         credName,
			CredentialID: credential.ID,
			PublicKey:    credential.PublicKey,
			Flags:        credential.Flags.MsgpByte(),
			SignCount:    uint64(credential.Authenticator.SignCount),
			LastUsedAt:   time.Now(),
		}

		if err := gormDB.Create(&newCred).Error; err != nil {
			if isDuplicateKeyError(err) {
				c.JSON(consts.StatusConflict, map[string]string{"error": "该 Passkey 凭证已注册"})
				return
			}
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": "保存凭证失败"})
			return
		}
		c.JSON(consts.StatusOK, map[string]string{"success": "true"})
	}
}

func WebAuthnLoginStart(gormDB *gorm.DB, cfg *db.Config) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		webAuthnCfg := cfg.GetWebAuthn()
		if !webAuthnCfg.Enabled || webAuthnCfg.RPID == "" {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "WebAuthn未启用"})
			return
		}

		w, err := newWebAuthnInstance(webAuthnCfg)
		if err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": "初始化WebAuthn失败"})
			return
		}

		assertion, sessionData, err := w.BeginDiscoverableLogin()
		if err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": "开始登录失败"})
			return
		}

		sessionID, err := generateSessionID()
		if err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": "生成会话ID失败"})
			return
		}
		if err := saveSession(gormDB, sessionID, sessionData); err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": "保存登录会话失败"})
			return
		}
		setAuthCookie(c, "webauthn_session", sessionID, 300, cfg)

		authOptions := assertion.Response
		c.JSON(consts.StatusOK, map[string]any{
			"challenge":        base64.RawURLEncoding.EncodeToString(authOptions.Challenge),
			"timeout":          authOptions.Timeout,
			"rpId":             authOptions.RelyingPartyID,
			"allowCredentials": authOptions.AllowedCredentials,
			"userVerification": authOptions.UserVerification,
		})
	}
}

func WebAuthnLoginFinish(gormDB *gorm.DB, cfg *db.Config) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		webAuthnCfg := cfg.GetWebAuthn()
		if !webAuthnCfg.Enabled || webAuthnCfg.RPID == "" {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "WebAuthn未启用"})
			return
		}

		sessionID := string(c.Cookie("webauthn_session"))
		setAuthCookie(c, "webauthn_session", "", -1, cfg)
		if sessionID == "" {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "会话无效"})
			return
		}

		sessionRaw := consumeSession(gormDB, sessionID)
		if sessionRaw == nil {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "会话已过期"})
			return
		}
		sessionData, ok := sessionRaw.(*webauthn.SessionData)
		if !ok {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "会话类型错误"})
			return
		}

		w, err := newWebAuthnInstance(webAuthnCfg)
		if err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": "初始化WebAuthn失败"})
			return
		}

		body, err := c.Body()
		if err != nil {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "读取请求体失败"})
			return
		}

		parsedAssertion, err := protocol.ParseCredentialRequestResponseBytes(body)
		if err != nil {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "解析登录响应失败: " + err.Error()})
			return
		}

		handler := func(rawID []byte, userHandle []byte) (webauthn.User, error) {
			return loadWebAuthnUser(gormDB, userHandle)
		}

		user, credential, err := w.ValidatePasskeyLogin(handler, *sessionData, parsedAssertion)
		if err != nil {
			slog.Error("webauthn login validation failed", "error", err, "rpID", webAuthnCfg.RPID, "rpOrigins", webAuthnCfg.RPOrigins)
			c.JSON(consts.StatusUnauthorized, map[string]string{"error": "Passkey验证失败: " + err.Error()})
			return
		}

		if credential.Authenticator.CloneWarning {
			slog.Warn("webauthn clone warning detected", "credentialIDLen", len(credential.ID))
			c.JSON(consts.StatusUnauthorized, map[string]string{"error": "检测到异常或克隆的 Passkey 凭证"})
			return
		}

		var dbUser models.User
		webAuthnID, err := uuidFromBytes(user.WebAuthnID())
		if err != nil {
			c.JSON(consts.StatusNotFound, map[string]string{"error": "用户不存在"})
			return
		}
		if err := gormDB.Where("id = ?", webAuthnID).First(&dbUser).Error; err != nil {
			c.JSON(consts.StatusNotFound, map[string]string{"error": "用户不存在"})
			return
		}

		res := gormDB.Model(&models.WebAuthnCredential{}).
			Where("user_id = ? AND credential_id = ?", webAuthnID, credential.ID).
			Updates(map[string]any{
				"sign_count":   credential.Authenticator.SignCount,
				"flags":        credential.Flags.MsgpByte(),
				"last_used_at": time.Now(),
			})
		if res.Error != nil {
			slog.Error("failed to update webauthn credential metadata", "error", res.Error, "userId", webAuthnID)
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": "更新凭证状态失败"})
			return
		}
		if res.RowsAffected == 0 {
			c.JSON(consts.StatusUnauthorized, map[string]string{"error": "Passkey 凭证不存在"})
			return
		}

		token, err := generateToken(&dbUser)
		if err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": "生成token失败"})
			return
		}
		setAuthCookie(c, "auth_token", token, cookieMaxAge, cfg)
		c.JSON(consts.StatusOK, map[string]any{
			"user": map[string]any{
				"id":       dbUser.ID,
				"username": dbUser.Username,
				"role":     dbUser.Role,
			},
		})
	}
}

func WebAuthnListCredentials(gormDB *gorm.DB) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		claims := middleware.GetUser(c)
		if claims == nil {
			c.JSON(consts.StatusUnauthorized, map[string]string{"error": "未登录"})
			return
		}

		var creds []models.WebAuthnCredential
		gormDB.Where("user_id = ?", claims.UserID).Find(&creds)

		result := make([]map[string]any, len(creds))
		for i := range creds {
			cred := &creds[i]
			result[i] = map[string]any{
				"id":         cred.ID,
				"name":       cred.Name,
				"createdAt":  cred.CreatedAt,
				"lastUsedAt": cred.LastUsedAt,
			}
		}
		c.JSON(consts.StatusOK, result)
	}
}

func WebAuthnDeleteCredential(gormDB *gorm.DB) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		claims := middleware.GetUser(c)
		if claims == nil {
			c.JSON(consts.StatusUnauthorized, map[string]string{"error": "未登录"})
			return
		}

		credID, err := uuid.Parse(c.Param("id"))
		if err != nil {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "无效的凭证ID"})
			return
		}
		result := gormDB.Where("id = ? AND user_id = ?", credID, claims.UserID).Delete(&models.WebAuthnCredential{})
		if result.Error != nil {
			writeInternalError(c, result.Error)
			return
		}
		if result.RowsAffected == 0 {
			c.JSON(consts.StatusNotFound, map[string]string{"error": "凭证不存在"})
			return
		}

		c.JSON(consts.StatusOK, map[string]bool{"success": true})
	}
}
