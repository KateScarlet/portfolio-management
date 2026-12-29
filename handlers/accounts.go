package handlers

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"uuid"

	"portfolio-management/internal/accountsync"
	"portfolio-management/internal/marketsource"
	"portfolio-management/internal/scheduler"
	"portfolio-management/middleware"
	"portfolio-management/models"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/protocol/consts"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// AccountResponse enriches models.Account with non-sensitive API sync summary when applicable.
type AccountResponse struct {
	models.Account
	SyncConfig *models.AccountSyncSummary `json:"syncConfig,omitempty"`
}

type accountSyncInput struct {
	Provider            string                  `json:"provider"`
	TargetPortfolioID   *uuid.UUID              `json:"targetPortfolioId"`
	Credentials         accountsync.Credentials `json:"credentials"`
	SyncMode            string                  `json:"syncMode"`
	SyncIntervalMinutes *int                    `json:"syncIntervalMinutes"`
	Enabled             *bool                   `json:"enabled"`
}

func firstSyncScheduler(schedulers []*scheduler.AccountSyncScheduler) *scheduler.AccountSyncScheduler {
	if len(schedulers) > 0 {
		return schedulers[0]
	}
	return nil
}

func enrichSyncSummary(cfg models.AccountSyncConfig, syncSched *scheduler.AccountSyncScheduler) *models.AccountSyncSummary {
	summary := cfg.ToSummary()
	if syncSched == nil || syncSched.Registry() == nil || syncSched.Cipher() == nil || len(cfg.EncryptedCredentials) == 0 {
		return summary
	}
	provider, ok := syncSched.Registry().Get(cfg.Provider)
	if !ok {
		return summary
	}
	creds, err := syncSched.Cipher().DecryptCredentials(cfg.EncryptedCredentials)
	if err != nil {
		return summary
	}
	var optionValues map[string]string
	for _, f := range provider.Meta().CredentialFields {
		// Strictly expose only non-secret option/selector fields (e.g. scopes),
		// never API keys, app keys, or other credentials.
		if f.Secret || len(f.Options) == 0 {
			continue
		}
		val := strings.TrimSpace(creds[f.Key])
		if val == "" {
			val = strings.TrimSpace(f.DefaultValue)
		}
		if val == "" {
			continue
		}
		if optionValues == nil {
			optionValues = make(map[string]string)
		}
		optionValues[f.Key] = val
	}
	if len(optionValues) > 0 {
		summary.OptionValues = optionValues
	}
	return summary
}

func ListAccounts(db *gorm.DB, syncSchedulers ...*scheduler.AccountSyncScheduler) app.HandlerFunc {
	syncSched := firstSyncScheduler(syncSchedulers)
	return func(ctx context.Context, c *app.RequestContext) {
		user := middleware.GetUser(c)
		if user == nil {
			c.JSON(consts.StatusUnauthorized, map[string]string{"error": "未登录"})
			return
		}

		accounts, err := gorm.G[models.Account](db).Where("user_id = ?", user.UserID).Order("is_default DESC, created_at ASC").Find(ctx)
		if err != nil {
			writeInternalError(c, err)
			return
		}

		configs, err := gorm.G[models.AccountSyncConfig](db).Where("user_id = ?", user.UserID).Find(ctx)
		if err != nil {
			writeInternalError(c, err)
			return
		}
		configMap := make(map[uuid.UUID]*models.AccountSyncSummary, len(configs))
		for i := range configs {
			configMap[configs[i].AccountID] = enrichSyncSummary(configs[i], syncSched)
		}

		resp := make([]AccountResponse, len(accounts))
		for i := range accounts {
			if accounts[i].ManagementType == "" {
				accounts[i].ManagementType = models.AccountManagementManual
			}
			resp[i] = AccountResponse{
				Account:    accounts[i],
				SyncConfig: configMap[accounts[i].ID],
			}
		}
		c.JSON(consts.StatusOK, resp)
	}
}

func CreateAccount(db *gorm.DB, syncSchedulers ...*scheduler.AccountSyncScheduler) app.HandlerFunc {
	syncSched := firstSyncScheduler(syncSchedulers)
	return func(ctx context.Context, c *app.RequestContext) {
		user := middleware.GetUser(c)
		if user == nil {
			c.JSON(consts.StatusUnauthorized, map[string]string{"error": "未登录"})
			return
		}

		var body struct {
			Name           string            `json:"name"`
			Description    string            `json:"description"`
			Broker         string            `json:"broker"`
			ManagementType string            `json:"managementType"`
			SyncConfig     *accountSyncInput `json:"syncConfig"`
		}
		if err := c.BindAndValidate(&body); err != nil {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}

		body.Name = strings.TrimSpace(body.Name)
		if body.Name == "" {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "账户名称不能为空"})
			return
		}

		mgmtType := strings.ToLower(strings.TrimSpace(body.ManagementType))
		if mgmtType == "" {
			mgmtType = models.AccountManagementManual
		}
		if mgmtType != models.AccountManagementManual && mgmtType != models.AccountManagementAPI {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "无效的账户管理方式，仅支持 manual 或 api"})
			return
		}

		account := models.Account{
			ID:             uuid.New(),
			UserID:         user.UserID,
			Name:           body.Name,
			Description:    body.Description,
			Broker:         body.Broker,
			ManagementType: mgmtType,
		}

		if mgmtType == models.AccountManagementManual {
			if err := gorm.G[models.Account](db).Create(ctx, &account); err != nil {
				writeInternalError(c, err)
				return
			}
			c.JSON(consts.StatusCreated, AccountResponse{Account: account})
			return
		}

		// API-managed account creation
		if syncSched == nil || syncSched.Registry() == nil || syncSched.Cipher() == nil {
			c.JSON(consts.StatusServiceUnavailable, map[string]string{"error": "API 同步服务未启用"})
			return
		}
		if body.SyncConfig == nil {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "API 托管账户必须提供同步配置"})
			return
		}

		providerID := strings.ToLower(strings.TrimSpace(body.SyncConfig.Provider))
		provider, ok := syncSched.Registry().Get(providerID)
		if !ok {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "不支持的同步平台: " + providerID})
			return
		}
		meta := provider.Meta()
		if err := accountsync.ValidateRequiredCredentials(meta, body.SyncConfig.Credentials); err != nil {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}

		syncMode := strings.ToLower(strings.TrimSpace(body.SyncConfig.SyncMode))
		if syncMode == "" {
			syncMode = meta.DefaultSyncMode
		}
		if !slices.Contains(meta.SupportedSyncModes, syncMode) {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "该平台不支持同步模式: " + syncMode})
			return
		}

		interval := 60
		if body.SyncConfig.SyncIntervalMinutes != nil {
			if *body.SyncConfig.SyncIntervalMinutes < 0 || *body.SyncConfig.SyncIntervalMinutes > models.MaxSyncIntervalMinutes {
				c.JSON(consts.StatusBadRequest, map[string]string{"error": fmt.Sprintf("同步间隔必须在 0 到 %d 分钟之间（7天）", models.MaxSyncIntervalMinutes)})
				return
			}
			interval = *body.SyncConfig.SyncIntervalMinutes
		}
		enabled := true
		if body.SyncConfig.Enabled != nil {
			enabled = *body.SyncConfig.Enabled
		}

		encrypted, err := syncSched.Cipher().EncryptCredentials(body.SyncConfig.Credentials)
		if err != nil {
			writeInternalError(c, err)
			return
		}
		hint := accountsync.MaskCredentialHint(body.SyncConfig.Credentials, meta.CredentialFields)

		var syncCfg models.AccountSyncConfig
		err = db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			var targetPortfolioID uuid.UUID
			if body.SyncConfig.TargetPortfolioID != nil && *body.SyncConfig.TargetPortfolioID != uuid.Nil() {
				owns, err := userOwnsPortfolio(tx, user.UserID, *body.SyncConfig.TargetPortfolioID)
				if err != nil {
					return err
				}
				if !owns {
					return &httpError{status: consts.StatusForbidden, msg: "无权使用指定的目标组合"}
				}
				targetPortfolioID = *body.SyncConfig.TargetPortfolioID
			} else {
				var defaultPortfolio models.Portfolio
				if err := tx.Where("user_id = ? AND is_default = ?", user.UserID, true).First(&defaultPortfolio).Error; err != nil {
					if errors.Is(err, gorm.ErrRecordNotFound) {
						return &httpError{status: consts.StatusBadRequest, msg: "未找到默认投资组合，请指定目标组合"}
					}
					return err
				}
				targetPortfolioID = defaultPortfolio.ID
			}

			if err := tx.Create(&account).Error; err != nil {
				return err
			}

			syncCfg = models.AccountSyncConfig{
				AccountID:            account.ID,
				UserID:               user.UserID,
				Provider:             providerID,
				TargetPortfolioID:    targetPortfolioID,
				EncryptedCredentials: encrypted,
				CredentialsHint:      hint,
				SyncMode:             syncMode,
				SyncIntervalMinutes:  interval,
				Enabled:              enabled,
				Status:               models.AccountSyncStatusIdle,
			}
			return tx.Create(&syncCfg).Error
		})
		if err != nil {
			writeHTTPError(c, err)
			return
		}

		syncSched.ScheduleAccount(account.ID)
		c.JSON(consts.StatusCreated, AccountResponse{
			Account:    account,
			SyncConfig: enrichSyncSummary(syncCfg, syncSched),
		})
	}
}

func UpdateAccount(db *gorm.DB, syncSchedulers ...*scheduler.AccountSyncScheduler) app.HandlerFunc {
	syncSched := firstSyncScheduler(syncSchedulers)
	return func(ctx context.Context, c *app.RequestContext) {
		user := middleware.GetUser(c)
		if user == nil {
			c.JSON(consts.StatusUnauthorized, map[string]string{"error": "未登录"})
			return
		}

		id, err := uuid.Parse(c.Param("id"))
		if err != nil {
			c.JSON(consts.StatusNotFound, map[string]string{"error": "账户不存在"})
			return
		}

		var body struct {
			Name           *string           `json:"name"`
			Description    *string           `json:"description"`
			Broker         *string           `json:"broker"`
			ManagementType *string           `json:"managementType"`
			SyncConfig     *accountSyncInput `json:"syncConfig"`
		}
		if err := c.BindAndValidate(&body); err != nil {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}

		updates := map[string]any{}
		if body.Name != nil {
			trimmed := strings.TrimSpace(*body.Name)
			if trimmed == "" {
				c.JSON(consts.StatusBadRequest, map[string]string{"error": "账户名称不能为空"})
				return
			}
			updates["name"] = trimmed
		}
		if body.Description != nil {
			updates["description"] = *body.Description
		}
		if body.Broker != nil {
			updates["broker"] = *body.Broker
		}

		if len(updates) == 0 && body.SyncConfig == nil && body.ManagementType == nil {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "没有可更新的字段"})
			return
		}

		var account models.Account
		var syncSummary *models.AccountSyncSummary
		var reschedule bool

		err = db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
				Where("user_id = ? AND id = ?", user.UserID, id).
				First(&account).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return &httpError{status: consts.StatusNotFound, msg: "账户不存在"}
				}
				return err
			}

			if body.ManagementType != nil && strings.ToLower(strings.TrimSpace(*body.ManagementType)) != account.ManagementType {
				return &httpError{status: consts.StatusBadRequest, msg: "不能直接修改账户管理方式，如需解除 API 托管请使用转为手工账户功能"}
			}

			if len(updates) > 0 {
				if err := tx.Model(&account).Clauses(clause.Returning{}).Updates(updates).Error; err != nil {
					return err
				}
			}

			if body.SyncConfig != nil {
				if !account.IsAPIManaged() {
					return &httpError{status: consts.StatusBadRequest, msg: "手工账户不支持配置 API 同步参数"}
				}
				if syncSched == nil || syncSched.Registry() == nil || syncSched.Cipher() == nil {
					return &httpError{status: consts.StatusServiceUnavailable, msg: "API 同步服务未启用"}
				}
				var cfg models.AccountSyncConfig
				if err := tx.Where("account_id = ? AND user_id = ?", account.ID, user.UserID).First(&cfg).Error; err != nil {
					if errors.Is(err, gorm.ErrRecordNotFound) {
						return &httpError{status: consts.StatusNotFound, msg: "同步配置不存在"}
					}
					return err
				}

				provider, ok := syncSched.Registry().Get(cfg.Provider)
				if !ok {
					return &httpError{status: consts.StatusBadRequest, msg: "不支持的同步平台: " + cfg.Provider}
				}
				meta := provider.Meta()

				cfgUpdates := map[string]any{}
				prevTargetPortfolioID := cfg.TargetPortfolioID
				if body.SyncConfig.TargetPortfolioID != nil && *body.SyncConfig.TargetPortfolioID != uuid.Nil() {
					owns, err := userOwnsPortfolio(tx, user.UserID, *body.SyncConfig.TargetPortfolioID)
					if err != nil {
						return err
					}
					if !owns {
						return &httpError{status: consts.StatusForbidden, msg: "无权使用指定的目标组合"}
					}
					cfgUpdates["target_portfolio_id"] = *body.SyncConfig.TargetPortfolioID
					cfg.TargetPortfolioID = *body.SyncConfig.TargetPortfolioID
				}
				if cfg.TargetPortfolioID != prevTargetPortfolioID {
					var accountHoldings []models.Holding
					if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
						Where("user_id = ? AND account_id = ? AND portfolio_id IN ?", user.UserID, account.ID, []uuid.UUID{prevTargetPortfolioID, cfg.TargetPortfolioID}).
						Order("id ASC").
						Find(&accountHoldings).Error; err != nil {
						return err
					}
					var apiHoldings []models.Holding
					existingSymbols := make(map[string]struct{})
					existingNoSym := make(map[[2]string]struct{})
					for i := range accountHoldings {
						h := accountHoldings[i]
						switch h.PortfolioID {
						case prevTargetPortfolioID:
							apiHoldings = append(apiHoldings, h)
						case cfg.TargetPortfolioID:
							if h.Symbol != "" {
								existingSymbols[h.Symbol] = struct{}{}
							} else {
								existingNoSym[[2]string{h.AssetId, h.Name}] = struct{}{}
							}
						}
					}
					if len(apiHoldings) > 0 {
						ids := make([]uuid.UUID, len(apiHoldings))
						for i := range apiHoldings {
							h := apiHoldings[i]
							var conflict bool
							if h.Symbol != "" {
								_, conflict = existingSymbols[h.Symbol]
							} else {
								_, conflict = existingNoSym[[2]string{h.AssetId, h.Name}]
							}
							if conflict {
								label := h.Symbol
								if label == "" {
									label = h.Name
								}
								if label != "" {
									return &httpError{status: consts.StatusConflict, msg: fmt.Sprintf("目标组合中该账户已存在相同持仓（%s），无法批量切换默认组合", label)}
								}
								return &httpError{status: consts.StatusConflict, msg: "目标组合中该账户已存在相同持仓，无法批量切换默认组合"}
							}
							ids[i] = h.ID
						}
						if err := tx.Model(&models.Holding{}).
							Where("id IN ?", ids).
							Update("portfolio_id", cfg.TargetPortfolioID).Error; err != nil {
							if errors.Is(err, gorm.ErrDuplicatedKey) {
								return &httpError{status: consts.StatusConflict, msg: "目标组合中该账户已存在相同持仓，无法批量切换默认组合"}
							}
							if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == "23505" {
								return &httpError{status: consts.StatusConflict, msg: "目标组合中该账户已存在相同持仓，无法批量切换默认组合"}
							}
							return err
						}
						if err := tx.Model(&models.Dividend{}).
							Where("holding_id IN ?", ids).
							Update("portfolio_id", cfg.TargetPortfolioID).Error; err != nil {
							return err
						}
					}
				}
				if body.SyncConfig.SyncMode != "" {
					mode := strings.ToLower(strings.TrimSpace(body.SyncConfig.SyncMode))
					if !slices.Contains(meta.SupportedSyncModes, mode) {
						return &httpError{status: consts.StatusBadRequest, msg: "该平台不支持同步模式: " + mode}
					}
					if mode != cfg.SyncMode {
						cfgUpdates["cursor"] = ""
						cfg.Cursor = ""
					}
					cfgUpdates["sync_mode"] = mode
					cfg.SyncMode = mode
				}
				if body.SyncConfig.SyncIntervalMinutes != nil {
					if *body.SyncConfig.SyncIntervalMinutes < 0 || *body.SyncConfig.SyncIntervalMinutes > models.MaxSyncIntervalMinutes {
						return &httpError{status: consts.StatusBadRequest, msg: fmt.Sprintf("同步间隔必须在 0 到 %d 分钟之间（7天）", models.MaxSyncIntervalMinutes)}
					}
					cfgUpdates["sync_interval_minutes"] = *body.SyncConfig.SyncIntervalMinutes
					cfg.SyncIntervalMinutes = *body.SyncConfig.SyncIntervalMinutes
				}
				if body.SyncConfig.Enabled != nil {
					cfgUpdates["enabled"] = *body.SyncConfig.Enabled
					cfg.Enabled = *body.SyncConfig.Enabled
				}

				if len(body.SyncConfig.Credentials) > 0 {
					merged, err := syncSched.Cipher().DecryptCredentials(cfg.EncryptedCredentials)
					if err != nil {
						merged = accountsync.Credentials{}
					}
					prevScopes := strings.TrimSpace(merged["scopes"])
					for k, v := range body.SyncConfig.Credentials {
						if trimmed := strings.TrimSpace(v); trimmed != "" {
							merged[k] = trimmed
						}
					}
					normalizeScopes := func(raw string) string {
						s := strings.ToLower(strings.TrimSpace(raw))
						if s == "" {
							return "all"
						}
						return s
					}
					if normalizeScopes(merged["scopes"]) != normalizeScopes(prevScopes) {
						cfgUpdates["cursor"] = ""
						cfg.Cursor = ""
					}
					if err := accountsync.ValidateRequiredCredentials(meta, merged); err != nil {
						return &httpError{status: consts.StatusBadRequest, msg: err.Error()}
					}
					enc, err := syncSched.Cipher().EncryptCredentials(merged)
					if err != nil {
						return err
					}
					hint := accountsync.MaskCredentialHint(merged, meta.CredentialFields)
					cfgUpdates["encrypted_credentials"] = enc
					cfgUpdates["credentials_hint"] = hint
					cfg.EncryptedCredentials = enc
					cfg.CredentialsHint = hint
				}

				if len(cfgUpdates) > 0 {
					if err := tx.Model(&models.AccountSyncConfig{}).Where("account_id = ?", account.ID).Updates(cfgUpdates).Error; err != nil {
						return err
					}
					reschedule = true
				}
				syncSummary = enrichSyncSummary(cfg, syncSched)
			} else if account.IsAPIManaged() {
				var cfg models.AccountSyncConfig
				if err := tx.Where("account_id = ? AND user_id = ?", account.ID, user.UserID).First(&cfg).Error; err == nil {
					syncSummary = enrichSyncSummary(cfg, syncSched)
				}
			}
			return nil
		})
		if err != nil {
			writeHTTPError(c, err)
			return
		}

		if reschedule && syncSched != nil {
			syncSched.ScheduleAccount(account.ID)
		}

		c.JSON(consts.StatusOK, AccountResponse{
			Account:    account,
			SyncConfig: syncSummary,
		})
	}
}

func DeleteAccount(db *gorm.DB, syncSchedulers ...*scheduler.AccountSyncScheduler) app.HandlerFunc {
	syncSched := firstSyncScheduler(syncSchedulers)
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

		var deletedAccount models.Account
		err = db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			var account models.Account
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
				Where("user_id = ? AND id = ?", user.UserID, accountID).
				First(&account).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return &httpError{status: consts.StatusNotFound, msg: "账户不存在"}
				}
				return err
			}
			if account.IsDefault {
				return &httpError{status: consts.StatusBadRequest, msg: "不能删除默认账户"}
			}
			deletedAccount = account

			// API-managed accounts clean up their synced holdings instead of merging them into the default manual account.
			if account.IsAPIManaged() {
				var apiHoldings []models.Holding
				if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
					Where("user_id = ? AND account_id = ?", user.UserID, account.ID).
					Find(&apiHoldings).Error; err != nil {
					return err
				}
				if len(apiHoldings) > 0 {
					ids := make([]uuid.UUID, len(apiHoldings))
					for i := range apiHoldings {
						ids[i] = apiHoldings[i].ID
					}
					if err := models.DeleteHoldingTagsByHoldingIDs(tx, ids); err != nil {
						return err
					}
					if err := tx.Where("holding_id IN ?", ids).Delete(&models.HoldingLot{}).Error; err != nil {
						return err
					}
					if err := tx.Where("holding_id IN ?", ids).Delete(&models.Dividend{}).Error; err != nil {
						return err
					}
					if err := tx.Model(&models.FundTransaction{}).Where("holding_id IN ?", ids).Update("holding_id", nil).Error; err != nil {
						return err
					}
					if err := tx.Where("id IN ?", ids).Delete(&models.Holding{}).Error; err != nil {
						return err
					}
				}
				if err := tx.Where("account_id = ?", account.ID).Delete(&models.AccountSyncConfig{}).Error; err != nil {
					return err
				}
				if _, err := gorm.G[models.Account](tx).Where("id = ?", account.ID).Delete(ctx); err != nil {
					return err
				}
				return nil
			}

			defaultAccount, err := gorm.G[models.Account](tx).Where("user_id = ? AND is_default = ?", user.UserID, true).First(ctx)
			if err != nil {
				return fmt.Errorf("未找到默认账户")
			}

			var sourceHoldings []models.Holding
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
				Where("user_id = ? AND account_id = ?", user.UserID, account.ID).
				Find(&sourceHoldings).Error; err != nil {
				return err
			}

			for i := range sourceHoldings {
				src := &sourceHoldings[i]
				var dst models.Holding
				var lookup *gorm.DB
				if src.Symbol != "" {
					lookup = tx.Clauses(clause.Locking{Strength: "UPDATE"}).
						Where("portfolio_id = ? AND symbol = ? AND account_id = ? AND symbol != ''", src.PortfolioID, src.Symbol, defaultAccount.ID).
						First(&dst)
				} else {
					lookup = tx.Clauses(clause.Locking{Strength: "UPDATE"}).
						Where("portfolio_id = ? AND name = ? AND asset_id = ? AND account_id = ? AND symbol = ''", src.PortfolioID, src.Name, src.AssetId, defaultAccount.ID).
						First(&dst)
				}

				if errors.Is(lookup.Error, gorm.ErrRecordNotFound) {
					if err := tx.Model(src).Update("account_id", defaultAccount.ID).Error; err != nil {
						return err
					}
					continue
				}
				if lookup.Error != nil {
					return lookup.Error
				}

				if dst.Currency != src.Currency || dst.Market != src.Market {
					return &httpError{
						status: consts.StatusConflict,
						msg:    "默认账户中存在同名但不同币种或市场的持仓，无法自动合并，请先手动处理",
					}
				}

				if err := tx.Model(&models.HoldingLot{}).Where("holding_id = ?", src.ID).Update("holding_id", dst.ID).Error; err != nil {
					return err
				}
				if err := tx.Model(&models.Dividend{}).Where("holding_id = ?", src.ID).Update("holding_id", dst.ID).Error; err != nil {
					return err
				}
				if err := tx.Model(&models.FundTransaction{}).Where("holding_id = ?", src.ID).Update("holding_id", dst.ID).Error; err != nil {
					return err
				}
				if err := models.MergeHoldingTags(tx, src.ID, dst.ID); err != nil {
					return err
				}

				dst.TotalDividends = dst.TotalDividends.Add(src.TotalDividends)
				if dst.Price.IsZero() && src.Price.IsPositive() {
					dst.Price = src.Price
				}
				if !src.Date.IsZero() && (dst.Date.IsZero() || src.Date.Before(dst.Date)) {
					dst.Date = src.Date
				}
				mergedLots, err := models.LoadLots(tx, dst.ID)
				if err != nil {
					return err
				}
				changedLots := models.RecalcSellLotCosts(dst.Symbol, mergedLots, uuid.Nil())
				for i := range changedLots {
					if err := tx.Model(&models.HoldingLot{}).
						Where("id = ? AND holding_id = ?", changedLots[i].ID, dst.ID).
						Update("cost", changedLots[i].Cost).Error; err != nil {
						return err
					}
				}
				if err := recalcHoldingWithCashDividends(tx, &dst, mergedLots); err != nil {
					return err
				}
				if err := tx.Save(&dst).Error; err != nil {
					return err
				}
				if err := tx.Delete(src).Error; err != nil {
					return err
				}
			}

			if _, err := gorm.G[models.Account](tx).Where("id = ?", account.ID).Delete(ctx); err != nil {
				return err
			}
			return nil
		})
		if err != nil {
			writeHTTPError(c, err)
			return
		}

		if deletedAccount.IsAPIManaged() && syncSched != nil {
			syncSched.UnscheduleAccount(deletedAccount.ID)
		}

		c.JSON(consts.StatusOK, map[string]bool{"success": true})
	}
}

// HoldingWithAccount is a Holding enriched with account metadata for the account view.
type HoldingWithAccount struct {
	models.Holding
	AccountName           string              `json:"accountName"`
	AccountManagementType string              `json:"accountManagementType"`
	Lots                  []models.HoldingLot `json:"lots"`
	Tags                  []models.Tag        `json:"tags,omitempty"`
}

// ListAllAccountHoldings returns all holdings across all portfolios with account names.
func ListAllAccountHoldings(db *gorm.DB, router *marketsource.Router) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		user := middleware.GetUser(c)
		if user == nil {
			c.JSON(consts.StatusUnauthorized, map[string]string{"error": "未登录"})
			return
		}

		accounts, err := gorm.G[models.Account](db).Where("user_id = ?", user.UserID).Find(ctx)
		if err != nil {
			writeInternalError(c, err)
			return
		}
		accountMap := make(map[uuid.UUID]models.Account, len(accounts))
		for _, a := range accounts {
			accountMap[a.ID] = a
		}

		includeHidden := c.Query("include_hidden") == "true"
		holdingQuery := gorm.G[models.Holding](db).Where("user_id = ?", user.UserID)
		if !includeHidden {
			holdingQuery = holdingQuery.Where("hidden = ?", false)
		}
		holdings, err := holdingQuery.Order("asset_id").Find(ctx)
		if err != nil {
			writeInternalError(c, err)
			return
		}

		holdingIDs := make([]uuid.UUID, len(holdings))
		for i := range holdings {
			holdingIDs[i] = holdings[i].ID
		}
		lotsMap, err := models.LoadLotsByHoldingIDs(db.WithContext(ctx), holdingIDs)
		if err != nil {
			writeInternalError(c, err)
			return
		}
		tagsMap, err := models.LoadTagsByHoldingIDs(db.WithContext(ctx), holdingIDs)
		if err != nil {
			writeInternalError(c, err)
			return
		}

		filterAccountID := c.Query("account_id")
		if filterAccountID != "" {
			filtered := make([]models.Holding, 0)
			for i := range holdings {
				if holdings[i].AccountID.String() == filterAccountID {
					filtered = append(filtered, holdings[i])
				}
			}
			holdings = filtered
		}

		if displayCurrency := normalizeCurrency(c.Query("currency")); displayCurrency != "" {
			if err := convertHoldingsCurrency(holdings, lotsMap, displayCurrency, router, user.UserID); err != nil {
				writeInternalError(c, err)
				return
			}
		}

		result := make([]HoldingWithAccount, len(holdings))
		for i := range holdings {
			acc := accountMap[holdings[i].AccountID]
			mgmtType := acc.ManagementType
			if mgmtType == "" {
				mgmtType = models.AccountManagementManual
			}
			result[i] = HoldingWithAccount{
				Holding:               holdings[i],
				AccountName:           acc.Name,
				AccountManagementType: mgmtType,
				Lots:                  lotsMap[holdings[i].ID],
				Tags:                  tagsMap[holdings[i].ID],
			}
		}

		c.JSON(consts.StatusOK, result)
	}
}

// ListAccountHoldings returns raw holdings for a specific account.
func ListAccountHoldings(db *gorm.DB, router *marketsource.Router) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		user := middleware.GetUser(c)
		if user == nil {
			c.JSON(consts.StatusUnauthorized, map[string]string{"error": "未登录"})
			return
		}

		accountID := c.Param("id")

		_, err := gorm.G[models.Account](db).Where("user_id = ? AND id = ?", user.UserID, accountID).First(ctx)
		if err != nil {
			c.JSON(consts.StatusNotFound, map[string]string{"error": "账户不存在"})
			return
		}

		includeHidden := c.Query("include_hidden") == "true"
		holdingQuery := gorm.G[models.Holding](db).Where("user_id = ? AND account_id = ?", user.UserID, accountID)
		if !includeHidden {
			holdingQuery = holdingQuery.Where("hidden = ?", false)
		}
		holdings, err := holdingQuery.Order("asset_id").Find(ctx)
		if err != nil {
			writeInternalError(c, err)
			return
		}

		holdingIDs := make([]uuid.UUID, len(holdings))
		for i := range holdings {
			holdingIDs[i] = holdings[i].ID
		}
		lotsMap, err := models.LoadLotsByHoldingIDs(db.WithContext(ctx), holdingIDs)
		if err != nil {
			writeInternalError(c, err)
			return
		}
		tagsMap, err := models.LoadTagsByHoldingIDs(db.WithContext(ctx), holdingIDs)
		if err != nil {
			writeInternalError(c, err)
			return
		}

		if displayCurrency := normalizeCurrency(c.Query("currency")); displayCurrency != "" {
			if err := convertHoldingsCurrency(holdings, lotsMap, displayCurrency, router, user.UserID); err != nil {
				writeInternalError(c, err)
				return
			}
		}

		type HoldingWithLots struct {
			models.Holding
			Lots []models.HoldingLot `json:"lots"`
			Tags []models.Tag        `json:"tags,omitempty"`
		}
		result := make([]HoldingWithLots, len(holdings))
		for i := range holdings {
			result[i] = HoldingWithLots{
				Holding: holdings[i],
				Lots:    lotsMap[holdings[i].ID],
				Tags:    tagsMap[holdings[i].ID],
			}
		}

		c.JSON(consts.StatusOK, result)
	}
}
