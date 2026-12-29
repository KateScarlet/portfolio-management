package handlers

import (
	"context"
	"errors"
	"maps"
	"strings"
	"uuid"

	"portfolio-management/internal/accountsync"
	"portfolio-management/internal/scheduler"
	"portfolio-management/middleware"
	"portfolio-management/models"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/protocol/consts"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ListAccountProviders returns metadata for all registered external account sync providers.
func ListAccountProviders(registry *accountsync.Registry) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		user := middleware.GetUser(c)
		if user == nil {
			c.JSON(consts.StatusUnauthorized, map[string]string{"error": "未登录"})
			return
		}
		if registry == nil {
			c.JSON(consts.StatusOK, []accountsync.ProviderMeta{})
			return
		}
		c.JSON(consts.StatusOK, registry.ListMeta())
	}
}

// TestProviderCredentials validates unsaved credentials before creating an API account.
func TestProviderCredentials(registry *accountsync.Registry) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		user := middleware.GetUser(c)
		if user == nil {
			c.JSON(consts.StatusUnauthorized, map[string]string{"error": "未登录"})
			return
		}
		if registry == nil {
			c.JSON(consts.StatusServiceUnavailable, map[string]string{"error": "API 同步服务未启用"})
			return
		}

		var body struct {
			Provider    string                  `json:"provider"`
			Credentials accountsync.Credentials `json:"credentials"`
		}
		if err := c.BindJSON(&body); err != nil {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}

		provider, ok := registry.Get(strings.ToLower(strings.TrimSpace(body.Provider)))
		if !ok {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "不支持的同步平台: " + body.Provider})
			return
		}
		if err := accountsync.ValidateRequiredCredentials(provider.Meta(), body.Credentials); err != nil {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		updatedCreds, err := provider.Validate(ctx, body.Credentials)
		if err != nil {
			resp := map[string]any{"error": "连接测试失败: " + err.Error()}
			if len(updatedCreds) > 0 {
				resp["credentials"] = updatedCreds
			}
			c.JSON(consts.StatusBadRequest, resp)
			return
		}
		resp := map[string]any{"success": true, "message": "连接测试成功"}
		if len(updatedCreds) > 0 {
			resp["credentials"] = updatedCreds
		}
		c.JSON(consts.StatusOK, resp)
	}
}

func resolveOAuthProviderAndCreds(
	ctx context.Context,
	db *gorm.DB,
	sched *scheduler.AccountSyncScheduler,
	userID uuid.UUID,
	providerID string,
	accountIDStr string,
	inputCreds accountsync.Credentials,
) (accountsync.OAuthProvider, accountsync.Credentials, *models.AccountSyncConfig, *httpError) {
	if sched == nil || sched.Registry() == nil || sched.Cipher() == nil {
		return nil, nil, nil, &httpError{status: consts.StatusServiceUnavailable, msg: "API 同步服务未启用"}
	}

	mergedCreds := accountsync.Credentials{}
	var savedCfg *models.AccountSyncConfig
	resolvedProviderID := strings.ToLower(strings.TrimSpace(providerID))

	if trimmedID := strings.TrimSpace(accountIDStr); trimmedID != "" {
		accountID, err := uuid.Parse(trimmedID)
		if err != nil {
			return nil, nil, nil, &httpError{status: consts.StatusNotFound, msg: "账户不存在"}
		}
		var cfg models.AccountSyncConfig
		if err := db.WithContext(ctx).Where("account_id = ? AND user_id = ?", accountID, userID).First(&cfg).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, nil, nil, &httpError{status: consts.StatusNotFound, msg: "未找到该账户的 API 同步配置"}
			}
			return nil, nil, nil, &httpError{status: consts.StatusInternalServerError, msg: "读取账户同步配置失败"}
		}
		savedCfg = &cfg
		savedProviderID := strings.ToLower(strings.TrimSpace(cfg.Provider))
		if resolvedProviderID == "" {
			resolvedProviderID = savedProviderID
		} else if resolvedProviderID != savedProviderID {
			return nil, nil, nil, &httpError{status: consts.StatusBadRequest, msg: "请求的同步平台与账户已配置的同步平台不一致"}
		}
		decrypted, err := sched.Cipher().DecryptCredentials(cfg.EncryptedCredentials)
		if err != nil {
			return nil, nil, nil, &httpError{status: consts.StatusInternalServerError, msg: "解密已保存凭证失败"}
		}
		maps.Copy(mergedCreds, decrypted)
	}

	for k, v := range inputCreds {
		if strings.TrimSpace(v) != "" {
			mergedCreds[k] = strings.TrimSpace(v)
		}
	}

	p, ok := sched.Registry().Get(resolvedProviderID)
	if !ok {
		return nil, nil, nil, &httpError{status: consts.StatusBadRequest, msg: "不支持的同步平台: " + resolvedProviderID}
	}
	oauthProvider, ok := p.(accountsync.OAuthProvider)
	if !ok {
		return nil, nil, nil, &httpError{status: consts.StatusBadRequest, msg: "该平台不支持 OAuth 授权流"}
	}
	return oauthProvider, mergedCreds, savedCfg, nil
}

// BuildProviderOAuthURL generates a browser OAuth authorization URL for OAuth-based providers (e.g. Charles Schwab).
func BuildProviderOAuthURL(db *gorm.DB, sched *scheduler.AccountSyncScheduler) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		user := middleware.GetUser(c)
		if user == nil {
			c.JSON(consts.StatusUnauthorized, map[string]string{"error": "未登录"})
			return
		}

		var body struct {
			Provider    string                  `json:"provider"`
			AccountID   string                  `json:"accountId"`
			Credentials accountsync.Credentials `json:"credentials"`
		}
		if err := c.BindJSON(&body); err != nil {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}

		oauthProvider, creds, _, httpErr := resolveOAuthProviderAndCreds(
			ctx, db, sched, user.UserID, body.Provider, body.AccountID, body.Credentials,
		)
		if httpErr != nil {
			c.JSON(httpErr.status, map[string]string{"error": httpErr.msg})
			return
		}

		if scanProvider, ok := oauthProvider.(accountsync.ScanOAuthProvider); ok {
			authURL, sessionID, err := scanProvider.StartScanSession(ctx, user.UserID, creds)
			if err != nil {
				c.JSON(consts.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
			c.JSON(consts.StatusOK, map[string]string{
				"authUrl":   authURL,
				"sessionId": sessionID,
				"oauthFlow": "scan",
			})
			return
		}

		authURL, err := oauthProvider.BuildAuthURL(creds)
		if err != nil {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		c.JSON(consts.StatusOK, map[string]string{
			"authUrl":   authURL,
			"oauthFlow": "callback",
		})
	}
}

// ExchangeProviderOAuthCode exchanges an OAuth callback URL or authorization code for tokens.
// When accountId is provided, it also encrypts and persists the refreshed tokens directly to the account.
func ExchangeProviderOAuthCode(db *gorm.DB, sched *scheduler.AccountSyncScheduler) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		user := middleware.GetUser(c)
		if user == nil {
			c.JSON(consts.StatusUnauthorized, map[string]string{"error": "未登录"})
			return
		}

		var body struct {
			Provider    string                  `json:"provider"`
			AccountID   string                  `json:"accountId"`
			Credentials accountsync.Credentials `json:"credentials"`
			CallbackURL string                  `json:"callbackUrl"`
			SessionID   string                  `json:"sessionId"`
		}
		if err := c.BindJSON(&body); err != nil {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}

		oauthProvider, creds, savedCfg, httpErr := resolveOAuthProviderAndCreds(
			ctx, db, sched, user.UserID, body.Provider, body.AccountID, body.Credentials,
		)
		if httpErr != nil {
			c.JSON(httpErr.status, map[string]string{"error": httpErr.msg})
			return
		}

		codeOrSession := strings.TrimSpace(body.CallbackURL)
		if codeOrSession == "" {
			codeOrSession = strings.TrimSpace(body.SessionID)
		}
		var (
			updatedCreds accountsync.Credentials
			err          error
		)
		if scanProvider, ok := oauthProvider.(accountsync.ScanOAuthProvider); ok {
			sessionID := strings.TrimSpace(body.SessionID)
			if sessionID == "" {
				sessionID = codeOrSession
			}
			updatedCreds, err = scanProvider.ExchangeScanSession(ctx, user.UserID, creds, sessionID)
		} else {
			updatedCreds, err = oauthProvider.ExchangeCode(ctx, creds, codeOrSession)
		}
		if err != nil {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "换取授权 Token 失败: " + err.Error()})
			return
		}

		if savedCfg != nil {
			encrypted, err := sched.Cipher().EncryptCredentials(updatedCreds)
			if err != nil {
				writeInternalError(c, err)
				return
			}
			hint := accountsync.MaskCredentialHint(updatedCreds, oauthProvider.Meta().CredentialFields)
			updates := map[string]any{
				"encrypted_credentials": encrypted,
				"credentials_hint":      hint,
				"last_error":            "",
			}
			if savedCfg.Status == models.AccountSyncStatusError {
				updates["status"] = models.AccountSyncStatusIdle
			}
			if err := db.WithContext(ctx).Model(&models.AccountSyncConfig{}).
				Where("account_id = ? AND user_id = ?", savedCfg.AccountID, user.UserID).
				Updates(updates).Error; err != nil {
				writeInternalError(c, err)
				return
			}
			savedCfg.EncryptedCredentials = encrypted
			savedCfg.CredentialsHint = hint
			savedCfg.LastError = ""
			if savedCfg.Status == models.AccountSyncStatusError {
				savedCfg.Status = models.AccountSyncStatusIdle
			}
			c.JSON(consts.StatusOK, map[string]any{
				"success":    true,
				"message":    "OAuth 授权已更新并保存",
				"syncConfig": enrichSyncSummary(*savedCfg, sched),
			})
			return
		}

		c.JSON(consts.StatusOK, map[string]any{
			"success":     true,
			"message":     "OAuth Token 获取成功",
			"credentials": updatedCreds,
		})
	}
}

// TestAccountSync tests the saved credentials (or optional override) of an existing API-managed account.
func TestAccountSync(db *gorm.DB, sched *scheduler.AccountSyncScheduler) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		user := middleware.GetUser(c)
		if user == nil {
			c.JSON(consts.StatusUnauthorized, map[string]string{"error": "未登录"})
			return
		}
		if sched == nil || sched.Registry() == nil || sched.Cipher() == nil {
			c.JSON(consts.StatusServiceUnavailable, map[string]string{"error": "API 同步服务未启用"})
			return
		}

		accountID, err := uuid.Parse(c.Param("id"))
		if err != nil {
			c.JSON(consts.StatusNotFound, map[string]string{"error": "账户不存在"})
			return
		}

		var cfg models.AccountSyncConfig
		if err := db.WithContext(ctx).Where("account_id = ? AND user_id = ?", accountID, user.UserID).First(&cfg).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				c.JSON(consts.StatusNotFound, map[string]string{"error": "未找到该账户的 API 同步配置"})
				return
			}
			writeInternalError(c, err)
			return
		}

		provider, ok := sched.Registry().Get(cfg.Provider)
		if !ok {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "不支持的同步平台: " + cfg.Provider})
			return
		}

		creds, err := sched.Cipher().DecryptCredentials(cfg.EncryptedCredentials)
		if err != nil {
			writeInternalError(c, err)
			return
		}

		updatedCreds, valErr := provider.Validate(ctx, creds)
		if len(updatedCreds) > 0 {
			encrypted, encErr := sched.Cipher().EncryptCredentials(updatedCreds)
			if encErr != nil {
				if valErr != nil {
					c.JSON(consts.StatusBadRequest, map[string]string{"error": "连接测试失败: " + valErr.Error()})
					return
				}
				writeInternalError(c, encErr)
				return
			}
			hint := accountsync.MaskCredentialHint(updatedCreds, provider.Meta().CredentialFields)
			if updErr := db.WithContext(ctx).Model(&models.AccountSyncConfig{}).
				Where("account_id = ? AND user_id = ?", accountID, user.UserID).
				Updates(map[string]any{
					"encrypted_credentials": encrypted,
					"credentials_hint":      hint,
				}).Error; updErr != nil {
				if valErr != nil {
					c.JSON(consts.StatusBadRequest, map[string]string{"error": "连接测试失败: " + valErr.Error()})
					return
				}
				writeInternalError(c, updErr)
				return
			}
			cfg.EncryptedCredentials = encrypted
			cfg.CredentialsHint = hint
		}
		if valErr != nil {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "连接测试失败: " + valErr.Error()})
			return
		}
		c.JSON(consts.StatusOK, map[string]any{
			"success":    true,
			"message":    "连接测试成功",
			"syncConfig": enrichSyncSummary(cfg, sched),
		})
	}
}

// TriggerAccountSync triggers an immediate on-demand sync for an API-managed account.
func TriggerAccountSync(db *gorm.DB, sched *scheduler.AccountSyncScheduler) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		user := middleware.GetUser(c)
		if user == nil {
			c.JSON(consts.StatusUnauthorized, map[string]string{"error": "未登录"})
			return
		}
		if sched == nil {
			c.JSON(consts.StatusServiceUnavailable, map[string]string{"error": "API 同步服务未启用"})
			return
		}

		accountID, err := uuid.Parse(c.Param("id"))
		if err != nil {
			c.JSON(consts.StatusNotFound, map[string]string{"error": "账户不存在"})
			return
		}

		var account models.Account
		if err := db.WithContext(ctx).Where("id = ? AND user_id = ?", accountID, user.UserID).First(&account).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				c.JSON(consts.StatusNotFound, map[string]string{"error": "账户不存在"})
				return
			}
			writeInternalError(c, err)
			return
		}
		if !account.IsAPIManaged() {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "手工账户不支持 API 同步"})
			return
		}

		syncCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), scheduler.DefaultAccountSyncTimeout)
		defer cancel()

		res, err := sched.SyncNow(syncCtx, user.UserID, accountID)
		if err != nil {
			c.JSON(consts.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}

		var cfg models.AccountSyncConfig
		_ = db.WithContext(syncCtx).Where("account_id = ? AND user_id = ?", accountID, user.UserID).First(&cfg).Error

		c.JSON(consts.StatusOK, map[string]any{
			"success":    true,
			"result":     res,
			"syncConfig": enrichSyncSummary(cfg, sched),
		})
	}
}

// ConvertAccountToManual detaches API management, deletes stored credentials, and turns an account into a manual account.
func ConvertAccountToManual(db *gorm.DB, sched *scheduler.AccountSyncScheduler) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		user := middleware.GetUser(c)
		if user == nil {
			c.JSON(consts.StatusUnauthorized, map[string]string{"error": "未登录"})
			return
		}

		accountID, err := uuid.Parse(c.Param("id"))
		if err != nil {
			c.JSON(consts.StatusNotFound, map[string]string{"error": "账户不存在"})
			return
		}

		var account models.Account
		err = db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
				Where("id = ? AND user_id = ?", accountID, user.UserID).
				First(&account).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return &httpError{status: consts.StatusNotFound, msg: "账户不存在"}
				}
				return err
			}
			if !account.IsAPIManaged() {
				return &httpError{status: consts.StatusBadRequest, msg: "该账户已经是手工账户"}
			}
			if err := tx.Where("account_id = ? AND user_id = ?", account.ID, user.UserID).Delete(&models.AccountSyncConfig{}).Error; err != nil {
				return err
			}
			if err := tx.Model(&models.Holding{}).
				Where("account_id = ? AND user_id = ? AND hidden = ?", account.ID, user.UserID, true).
				Update("hidden", false).Error; err != nil {
				return err
			}

			var accountHoldings []models.Holding
			if err := tx.Where("account_id = ? AND user_id = ?", account.ID, user.UserID).Find(&accountHoldings).Error; err != nil {
				return err
			}
			type principalKey struct {
				portfolioID uuid.UUID
				currency    string
			}
			costByKey := make(map[principalKey]decimal.Decimal)
			var keyOrder []principalKey
			for _, h := range accountHoldings {
				if h.Cost.IsZero() {
					continue
				}
				cur := strings.TrimSpace(h.Currency)
				if cur == "" {
					cur = "CNY"
				}
				k := principalKey{portfolioID: h.PortfolioID, currency: cur}
				if _, exists := costByKey[k]; !exists {
					keyOrder = append(keyOrder, k)
				}
				costByKey[k] = costByKey[k].Add(h.Cost)
			}
			for _, k := range keyOrder {
				netCost := costByKey[k]
				if netCost.IsPositive() {
					if err := tx.Create(&models.FundTransaction{
						ID:          uuid.New(),
						UserID:      user.UserID,
						PortfolioID: k.portfolioID,
						Type:        "transfer_in",
						Amount:      netCost,
						Currency:    k.currency,
						Note:        "API账户转为手工管理转入本金",
					}).Error; err != nil {
						return err
					}
				} else if netCost.IsNegative() {
					if err := tx.Create(&models.FundTransaction{
						ID:          uuid.New(),
						UserID:      user.UserID,
						PortfolioID: k.portfolioID,
						Type:        "transfer_out",
						Amount:      netCost.Abs(),
						Currency:    k.currency,
						Note:        "API账户转为手工管理转出负成本",
					}).Error; err != nil {
						return err
					}
				}
			}

			if err := tx.Model(&account).Update("management_type", models.AccountManagementManual).Error; err != nil {
				return err
			}
			account.ManagementType = models.AccountManagementManual
			return nil
		})
		if err != nil {
			writeHTTPError(c, err)
			return
		}

		if sched != nil {
			sched.UnscheduleAccount(account.ID)
		}

		c.JSON(consts.StatusOK, AccountResponse{Account: account})
	}
}
