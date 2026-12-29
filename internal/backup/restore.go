package backup

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"uuid"

	"portfolio-management/models"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func validationErr(format string, args ...any) error {
	return &ValidationError{Message: fmt.Sprintf(format, args...)}
}

func dedupeImportName(base string, existing map[string]bool) string {
	if !existing[base] {
		return base
	}
	candidate := base + "（导入）"
	if !existing[candidate] {
		return candidate
	}
	for n := 2; ; n++ {
		candidate = fmt.Sprintf("%s（导入 %d）", base, n)
		if !existing[candidate] {
			return candidate
		}
	}
}

// ValidateBackup verifies backup structure, format version, referential integrity, and uniqueness constraints.
func ValidateBackup(file *BackupFile, mode RestoreMode) (BackupCounts, []string, error) {
	if file == nil {
		return BackupCounts{}, nil, validationErr("备份内容不能为空")
	}
	if mode != RestoreModeReplace && mode != RestoreModeMerge {
		return BackupCounts{}, nil, validationErr("无效的恢复模式，仅支持 replace 或 merge")
	}
	if file.Metadata.FormatVersion != FormatVersion {
		return BackupCounts{}, nil, validationErr("不支持的备份格式版本: %d（当前支持版本 %d）", file.Metadata.FormatVersion, FormatVersion)
	}

	d := &file.Data
	if len(d.Portfolios) == 0 {
		return BackupCounts{}, nil, validationErr("备份中至少需要包含一个投资组合")
	}

	var warnings []string

	portfolioIDs := make(map[uuid.UUID]bool, len(d.Portfolios))
	for i, p := range d.Portfolios {
		if p.ID == uuid.Nil() {
			return BackupCounts{}, nil, validationErr("第 %d 个投资组合缺少有效 ID", i+1)
		}
		if portfolioIDs[p.ID] {
			return BackupCounts{}, nil, validationErr("备份中存在重复的投资组合 ID: %s", p.ID)
		}
		if strings.TrimSpace(p.Name) == "" {
			return BackupCounts{}, nil, validationErr("第 %d 个投资组合名称不能为空", i+1)
		}
		portfolioIDs[p.ID] = true
	}

	accountIDs := make(map[uuid.UUID]bool, len(d.Accounts))
	var replaceFallbackAccID uuid.UUID
	for i, a := range d.Accounts {
		if a.ID == uuid.Nil() {
			return BackupCounts{}, nil, validationErr("第 %d 个账户缺少有效 ID", i+1)
		}
		if accountIDs[a.ID] {
			return BackupCounts{}, nil, validationErr("备份中存在重复的账户 ID: %s", a.ID)
		}
		if strings.TrimSpace(a.Name) == "" {
			return BackupCounts{}, nil, validationErr("第 %d 个账户名称不能为空", i+1)
		}
		accountIDs[a.ID] = true
		if mode == RestoreModeReplace && a.IsDefault && replaceFallbackAccID == uuid.Nil() {
			replaceFallbackAccID = a.ID
		}
	}
	if mode == RestoreModeReplace && replaceFallbackAccID == uuid.Nil() && len(d.Accounts) > 0 {
		replaceFallbackAccID = d.Accounts[0].ID
	}

	effectiveAccountKey := func(accID uuid.UUID) string {
		if accountIDs[accID] {
			return accID.String()
		}
		if mode == RestoreModeReplace && replaceFallbackAccID != uuid.Nil() {
			return replaceFallbackAccID.String()
		}
		return "<fallback>"
	}

	holdingIDs := make(map[uuid.UUID]bool, len(d.Holdings))
	symbolKeys := make(map[string]bool)
	manualKeys := make(map[string]bool)
	missingAccWarned := false
	for i, h := range d.Holdings {
		if h.ID == uuid.Nil() {
			return BackupCounts{}, nil, validationErr("第 %d 条持仓缺少有效 ID", i+1)
		}
		if holdingIDs[h.ID] {
			return BackupCounts{}, nil, validationErr("备份中存在重复的持仓 ID: %s", h.ID)
		}
		if !portfolioIDs[h.PortfolioID] {
			return BackupCounts{}, nil, validationErr("持仓 %s 引用了不存在的组合 ID: %s", h.ID, h.PortfolioID)
		}
		if !models.IsValidAssetID(h.AssetId) {
			return BackupCounts{}, nil, validationErr("持仓 %s 包含无效的资产大类: %s", h.ID, h.AssetId)
		}
		if h.Shares.IsNegative() || h.Price.IsNegative() || h.Value.IsNegative() || h.TotalDividends.IsNegative() {
			return BackupCounts{}, nil, validationErr("持仓 %s 的份额、价格、市值或分红不能为负数", h.ID)
		}
		if h.AccountID != uuid.Nil() && !accountIDs[h.AccountID] && !missingAccWarned {
			warnings = append(warnings, "部分持仓引用的账户不在备份中，恢复时将归入默认账户")
			missingAccWarned = true
		}
		effAccKey := effectiveAccountKey(h.AccountID)
		if h.Symbol != "" {
			k := h.PortfolioID.String() + "|" + h.Symbol + "|" + effAccKey
			if symbolKeys[k] {
				return BackupCounts{}, nil, validationErr("备份中存在重复持仓键: %s", h.Symbol)
			}
			symbolKeys[k] = true
		} else {
			k := h.PortfolioID.String() + "|" + h.Name + "|" + h.AssetId + "|" + effAccKey
			if manualKeys[k] {
				return BackupCounts{}, nil, validationErr("备份中存在重复手工资产: %s", h.Name)
			}
			manualKeys[k] = true
		}
		holdingIDs[h.ID] = true
	}

	lotIDs := make(map[uuid.UUID]bool, len(d.HoldingLots))
	for i, l := range d.HoldingLots {
		if l.ID == uuid.Nil() {
			return BackupCounts{}, nil, validationErr("第 %d 条交易批次缺少有效 ID", i+1)
		}
		if lotIDs[l.ID] {
			return BackupCounts{}, nil, validationErr("备份中存在重复的交易批次 ID: %s", l.ID)
		}
		if !holdingIDs[l.HoldingID] {
			return BackupCounts{}, nil, validationErr("交易批次 %s 引用了不存在的持仓 ID: %s", l.ID, l.HoldingID)
		}
		if l.Shares.IsNegative() || l.CostPrice.IsNegative() || l.Fee.IsNegative() {
			return BackupCounts{}, nil, validationErr("交易批次 %s 的股数、成本价或手续费不能为负数", l.ID)
		}
		lotIDs[l.ID] = true
	}

	divIDs := make(map[uuid.UUID]bool, len(d.Dividends))
	for i, dv := range d.Dividends {
		if dv.ID == uuid.Nil() {
			return BackupCounts{}, nil, validationErr("第 %d 条分红记录缺少有效 ID", i+1)
		}
		if divIDs[dv.ID] {
			return BackupCounts{}, nil, validationErr("备份中存在重复的分红 ID: %s", dv.ID)
		}
		if !portfolioIDs[dv.PortfolioID] {
			return BackupCounts{}, nil, validationErr("分红记录 %s 引用了不存在的组合 ID: %s", dv.ID, dv.PortfolioID)
		}
		if !holdingIDs[dv.HoldingID] {
			return BackupCounts{}, nil, validationErr("分红记录 %s 引用了不存在的持仓 ID: %s", dv.ID, dv.HoldingID)
		}
		if dv.Type != "cash" && dv.Type != "reinvest" {
			return BackupCounts{}, nil, validationErr("分红记录 %s 包含无效类型: %s", dv.ID, dv.Type)
		}
		divIDs[dv.ID] = true
	}

	fundKeys := make(map[string]bool, len(d.AvailableFunds))
	for i, f := range d.AvailableFunds {
		if !portfolioIDs[f.PortfolioID] {
			return BackupCounts{}, nil, validationErr("第 %d 条可用资金引用了不存在的组合 ID: %s", i+1, f.PortfolioID)
		}
		cur := strings.TrimSpace(f.Currency)
		if cur == "" {
			return BackupCounts{}, nil, validationErr("第 %d 条可用资金缺少币种", i+1)
		}
		fk := f.PortfolioID.String() + "|" + cur
		if fundKeys[fk] {
			return BackupCounts{}, nil, validationErr("备份中存在重复的可用资金币种: %s", cur)
		}
		fundKeys[fk] = true
	}

	for i, tx := range d.FundTransactions {
		if !portfolioIDs[tx.PortfolioID] {
			return BackupCounts{}, nil, validationErr("第 %d 条资金流水引用了不存在的组合 ID: %s", i+1, tx.PortfolioID)
		}
		if strings.TrimSpace(tx.Type) == "" || strings.TrimSpace(tx.Currency) == "" {
			return BackupCounts{}, nil, validationErr("第 %d 条资金流水缺少类型或币种", i+1)
		}
	}

	for i, r := range d.Records {
		if !portfolioIDs[r.PortfolioID] {
			return BackupCounts{}, nil, validationErr("第 %d 条快照记录引用了不存在的组合 ID: %s", i+1, r.PortfolioID)
		}
		if r.Timestamp.IsZero() {
			return BackupCounts{}, nil, validationErr("第 %d 条快照记录缺少时间戳", i+1)
		}
	}

	settingKeys := make(map[string]bool, len(d.Settings))
	for i, st := range d.Settings {
		if strings.TrimSpace(st.Key) == "" {
			return BackupCounts{}, nil, validationErr("第 %d 条设置项缺少键名", i+1)
		}
		if st.PortfolioID != uuid.Nil() && !portfolioIDs[st.PortfolioID] {
			return BackupCounts{}, nil, validationErr("设置项 %s 引用了不存在的组合 ID: %s", st.Key, st.PortfolioID)
		}
		if st.Key == "syncInterval" {
			mins, err := strconv.Atoi(st.Value)
			if err != nil {
				return BackupCounts{}, nil, validationErr("设置项 syncInterval 必须为有效整数")
			}
			if mins < 0 || mins > models.MaxSyncIntervalMinutes {
				return BackupCounts{}, nil, validationErr("设置项 syncInterval 必须在 0 到 %d 分钟之间（7天）", models.MaxSyncIntervalMinutes)
			}
		}
		sk := st.Key + "|" + st.PortfolioID.String()
		if settingKeys[sk] {
			return BackupCounts{}, nil, validationErr("备份中存在重复的设置项: %s", st.Key)
		}
		settingKeys[sk] = true
	}

	tagIDs := make(map[uuid.UUID]bool, len(d.Tags))
	tagKeys := make(map[string]bool, len(d.Tags))
	for i, tg := range d.Tags {
		if tg.ID == uuid.Nil() {
			return BackupCounts{}, nil, validationErr("第 %d 个标签缺少有效 ID", i+1)
		}
		if tagIDs[tg.ID] {
			return BackupCounts{}, nil, validationErr("备份中存在重复的标签 ID: %s", tg.ID)
		}
		name, err := models.ValidateTagName(tg.Name)
		if err != nil {
			return BackupCounts{}, nil, validationErr("第 %d 个标签名称无效: %s", i+1, err.Error())
		}
		groupName, err := models.ValidateTagGroupName(tg.GroupName)
		if err != nil {
			return BackupCounts{}, nil, validationErr("第 %d 个标签分组无效: %s", i+1, err.Error())
		}
		if _, err := models.NormalizeTagColor(tg.Color); err != nil {
			return BackupCounts{}, nil, validationErr("第 %d 个标签颜色无效: %s", i+1, err.Error())
		}
		tk := strings.ToLower(groupName) + "\x00" + strings.ToLower(name)
		if tagKeys[tk] {
			return BackupCounts{}, nil, validationErr("备份中存在重复的标签: %s", models.FormatTagCSVLabel(models.Tag{GroupName: groupName, Name: name}))
		}
		tagIDs[tg.ID] = true
		tagKeys[tk] = true
	}

	holdingTagKeys := make(map[string]bool, len(d.HoldingTags))
	for i, ht := range d.HoldingTags {
		if !holdingIDs[ht.HoldingID] {
			return BackupCounts{}, nil, validationErr("第 %d 条持仓标签关联引用了不存在的持仓 ID: %s", i+1, ht.HoldingID)
		}
		if !tagIDs[ht.TagID] {
			return BackupCounts{}, nil, validationErr("第 %d 条持仓标签关联引用了不存在的标签 ID: %s", i+1, ht.TagID)
		}
		hk := ht.HoldingID.String() + "|" + ht.TagID.String()
		if holdingTagKeys[hk] {
			return BackupCounts{}, nil, validationErr("备份中存在重复的持仓标签关联")
		}
		holdingTagKeys[hk] = true
	}

	hundred := decimal.NewFromInt(100)
	targetKeys := make(map[string]bool, len(d.PortfolioTagTargets))
	for i, tt := range d.PortfolioTagTargets {
		if !portfolioIDs[tt.PortfolioID] {
			return BackupCounts{}, nil, validationErr("第 %d 条标签目标占比引用了不存在的组合 ID: %s", i+1, tt.PortfolioID)
		}
		if !tagIDs[tt.TagID] {
			return BackupCounts{}, nil, validationErr("第 %d 条标签目标占比引用了不存在的标签 ID: %s", i+1, tt.TagID)
		}
		if tt.TargetPct.IsNegative() || tt.TargetPct.GreaterThan(hundred) {
			return BackupCounts{}, nil, validationErr("第 %d 条标签目标占比必须在 0 到 100 之间", i+1)
		}
		tk := tt.PortfolioID.String() + "|" + tt.TagID.String()
		if targetKeys[tk] {
			return BackupCounts{}, nil, validationErr("备份中存在重复的组合标签目标配置")
		}
		targetKeys[tk] = true
	}

	counts := BackupCounts{
		Portfolios:          len(d.Portfolios),
		Accounts:            len(d.Accounts),
		Holdings:            len(d.Holdings),
		HoldingLots:         len(d.HoldingLots),
		Dividends:           len(d.Dividends),
		AvailableFunds:      len(d.AvailableFunds),
		FundTransactions:    len(d.FundTransactions),
		Records:             len(d.Records),
		Settings:            len(d.Settings),
		Tags:                len(d.Tags),
		HoldingTags:         len(d.HoldingTags),
		PortfolioTagTargets: len(d.PortfolioTagTargets),
	}

	if mode == RestoreModeReplace && !file.Metadata.IncludesSecrets {
		warnings = append(warnings, "该备份不包含通知密钥（Telegram Bot Token / Bark Device Key），覆盖恢复后如需推送请重新填写")
	}
	if warnings == nil {
		warnings = []string{}
	}
	return counts, warnings, nil
}

// RestoreUserBackup validates and atomically restores a backup archive into userID's namespace.
// All primary and foreign UUIDs are remapped to prevent cross-user collisions or hijacking.
func RestoreUserBackup(ctx context.Context, db *gorm.DB, userID uuid.UUID, file *BackupFile, mode RestoreMode, dryRun bool) (*RestoreResult, error) {
	counts, warnings, err := ValidateBackup(file, mode)
	if err != nil {
		return nil, err
	}

	result := &RestoreResult{
		DryRun:   dryRun,
		Mode:     mode,
		Metadata: file.Metadata,
		Counts:   counts,
		Warnings: warnings,
	}
	if dryRun {
		return result, nil
	}

	d := &file.Data
	portfolioIDMap := make(map[uuid.UUID]uuid.UUID, len(d.Portfolios))
	accountIDMap := make(map[uuid.UUID]uuid.UUID, len(d.Accounts))
	holdingIDMap := make(map[uuid.UUID]uuid.UUID, len(d.Holdings))
	lotIDMap := make(map[uuid.UUID]uuid.UUID, len(d.HoldingLots))
	txIDMap := make(map[uuid.UUID]uuid.UUID, len(d.FundTransactions))
	tagIDMap := make(map[uuid.UUID]uuid.UUID, len(d.Tags))

	restoredPortfolioIDs := make([]uuid.UUID, 0, len(d.Portfolios))
	var removedSyncAccountIDs []uuid.UUID

	err = db.Transaction(func(tx *gorm.DB) error {
		// Serialize concurrent restores (and default portfolio/account creation)
		// for the same user under PostgreSQL READ COMMITTED.
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtext('backup_restore'), hashtext(?))", userID.String()).Error; err != nil {
			return err
		}
		var user models.User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Select("id").
			Where("id = ?", userID).
			First(&user).Error; err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}

		existingPortfolioNames := make(map[string]bool)
		existingAccountNames := make(map[string]bool)
		existingUserSettings := make(map[string]bool)
		existingTagsByKey := make(map[string]uuid.UUID)
		var fallbackAccountID uuid.UUID

		if mode == RestoreModeReplace {
			if err := tx.Where("holding_id IN (SELECT id FROM holdings WHERE user_id = ?) OR tag_id IN (SELECT id FROM tags WHERE user_id = ?)", userID, userID).Delete(&models.HoldingTag{}).Error; err != nil {
				return err
			}
			if _, err := gorm.G[models.PortfolioTagTarget](tx).Where("user_id = ?", userID).Delete(ctx); err != nil {
				return err
			}
			if _, err := gorm.G[models.Tag](tx).Where("user_id = ?", userID).Delete(ctx); err != nil {
				return err
			}
			if err := tx.Where("holding_id IN (SELECT id FROM holdings WHERE user_id = ?)", userID).Delete(&models.HoldingLot{}).Error; err != nil {
				return err
			}
			if _, err := gorm.G[models.Dividend](tx).Where("user_id = ?", userID).Delete(ctx); err != nil {
				return err
			}
			if _, err := gorm.G[models.Holding](tx).Where("user_id = ?", userID).Delete(ctx); err != nil {
				return err
			}
			if _, err := gorm.G[models.PortfolioRecord](tx).Where("user_id = ?", userID).Delete(ctx); err != nil {
				return err
			}
			if _, err := gorm.G[models.Setting](tx).Where("user_id = ?", userID).Delete(ctx); err != nil {
				return err
			}
			if _, err := gorm.G[models.AvailableFund](tx).Where("user_id = ?", userID).Delete(ctx); err != nil {
				return err
			}
			if _, err := gorm.G[models.FundTransaction](tx).Where("user_id = ?", userID).Delete(ctx); err != nil {
				return err
			}
			var syncCfgs []models.AccountSyncConfig
			if err := tx.Select("account_id").Where("user_id = ?", userID).Find(&syncCfgs).Error; err != nil {
				return err
			}
			for _, cfg := range syncCfgs {
				removedSyncAccountIDs = append(removedSyncAccountIDs, cfg.AccountID)
			}
			if _, err := gorm.G[models.AccountSyncConfig](tx).Where("user_id = ?", userID).Delete(ctx); err != nil {
				return err
			}
			if _, err := gorm.G[models.Portfolio](tx).Where("user_id = ?", userID).Delete(ctx); err != nil {
				return err
			}
			if _, err := gorm.G[models.Account](tx).Where("user_id = ?", userID).Delete(ctx); err != nil {
				return err
			}
		} else {
			existingPortfolios, err := gorm.G[models.Portfolio](tx).Where("user_id = ?", userID).Find(ctx)
			if err != nil {
				return err
			}
			for _, p := range existingPortfolios {
				existingPortfolioNames[p.Name] = true
			}
			existingAccounts, err := gorm.G[models.Account](tx).Where("user_id = ?", userID).Order("is_default DESC, created_at ASC").Find(ctx)
			if err != nil {
				return err
			}
			for _, a := range existingAccounts {
				existingAccountNames[a.Name] = true
				if fallbackAccountID == uuid.Nil() {
					fallbackAccountID = a.ID
				}
			}
			userSettings, err := gorm.G[models.Setting](tx).Where("user_id = ? AND portfolio_id = ?", userID, uuid.Nil()).Find(ctx)
			if err != nil {
				return err
			}
			for _, st := range userSettings {
				existingUserSettings[st.Key] = true
			}
			existingTags, err := gorm.G[models.Tag](tx).Where("user_id = ?", userID).Find(ctx)
			if err != nil {
				return err
			}
			for _, tg := range existingTags {
				tk := strings.ToLower(tg.GroupName) + "\x00" + strings.ToLower(tg.Name)
				existingTagsByKey[tk] = tg.ID
			}
		}

		// 1. Accounts
		newAccounts := make([]models.Account, 0, len(d.Accounts)+1)
		defaultAccIdx := -1
		for i, a := range d.Accounts {
			newID := uuid.New()
			accountIDMap[a.ID] = newID
			name := strings.TrimSpace(a.Name)
			if mode == RestoreModeMerge {
				name = dedupeImportName(name, existingAccountNames)
			}
			existingAccountNames[name] = true
			isDefault := false
			if mode == RestoreModeReplace && a.IsDefault && defaultAccIdx == -1 {
				isDefault = true
				defaultAccIdx = i
			}
			newAccounts = append(newAccounts, models.Account{
				ID:          newID,
				UserID:      userID,
				Name:        name,
				Description: a.Description,
				Broker:      a.Broker,
				IsDefault:   isDefault,
				CreatedAt:   a.CreatedAt,
			})
		}

		if mode == RestoreModeReplace {
			if len(newAccounts) == 0 {
				defAcc := models.Account{
					ID:        uuid.New(),
					UserID:    userID,
					Name:      "默认账户",
					IsDefault: true,
				}
				newAccounts = append(newAccounts, defAcc)
				fallbackAccountID = defAcc.ID
			} else {
				if defaultAccIdx == -1 {
					newAccounts[0].IsDefault = true
					defaultAccIdx = 0
				}
				fallbackAccountID = newAccounts[defaultAccIdx].ID
			}
		} else if fallbackAccountID == uuid.Nil() {
			if len(newAccounts) > 0 {
				newAccounts[0].IsDefault = true
				fallbackAccountID = newAccounts[0].ID
			} else {
				defAcc := models.Account{
					ID:        uuid.New(),
					UserID:    userID,
					Name:      "默认账户",
					IsDefault: true,
				}
				newAccounts = append(newAccounts, defAcc)
				fallbackAccountID = defAcc.ID
			}
		}

		if len(newAccounts) > 0 {
			if err := tx.Create(&newAccounts).Error; err != nil {
				return err
			}
		}

		// 2. Portfolios
		newPortfolios := make([]models.Portfolio, 0, len(d.Portfolios))
		defaultPfIdx := -1
		for i, p := range d.Portfolios {
			newID := uuid.New()
			portfolioIDMap[p.ID] = newID
			restoredPortfolioIDs = append(restoredPortfolioIDs, newID)
			name := strings.TrimSpace(p.Name)
			if mode == RestoreModeMerge {
				name = dedupeImportName(name, existingPortfolioNames)
			}
			existingPortfolioNames[name] = true
			isDefault := false
			if mode == RestoreModeReplace && p.IsDefault && defaultPfIdx == -1 {
				isDefault = true
				defaultPfIdx = i
			}
			newPortfolios = append(newPortfolios, models.Portfolio{
				ID:          newID,
				UserID:      userID,
				Name:        name,
				Description: p.Description,
				IsDefault:   isDefault,
				CreatedAt:   p.CreatedAt,
			})
		}
		if mode == RestoreModeReplace && defaultPfIdx == -1 {
			newPortfolios[0].IsDefault = true
		}
		if err := tx.Create(&newPortfolios).Error; err != nil {
			return err
		}

		// 3. Holdings
		newHoldings := make([]models.Holding, 0, len(d.Holdings))
		resolvedSymbolKeys := make(map[string]bool, len(d.Holdings))
		resolvedManualKeys := make(map[string]bool, len(d.Holdings))
		for _, h := range d.Holdings {
			newID := uuid.New()
			holdingIDMap[h.ID] = newID
			pfID := portfolioIDMap[h.PortfolioID]
			accID := fallbackAccountID
			if mapped, ok := accountIDMap[h.AccountID]; ok {
				accID = mapped
			}
			if h.Symbol != "" {
				k := pfID.String() + "|" + h.Symbol + "|" + accID.String()
				if resolvedSymbolKeys[k] {
					return validationErr("备份中存在重复持仓键: %s", h.Symbol)
				}
				resolvedSymbolKeys[k] = true
			} else {
				k := pfID.String() + "|" + h.Name + "|" + h.AssetId + "|" + accID.String()
				if resolvedManualKeys[k] {
					return validationErr("备份中存在重复手工资产: %s", h.Name)
				}
				resolvedManualKeys[k] = true
			}
			currency := strings.TrimSpace(h.Currency)
			if currency == "" {
				currency = "CNY"
			}
			newHoldings = append(newHoldings, models.Holding{
				ID:             newID,
				UserID:         userID,
				PortfolioID:    pfID,
				AccountID:      accID,
				AssetId:        h.AssetId,
				Symbol:         h.Symbol,
				Name:           h.Name,
				Market:         h.Market,
				Currency:       currency,
				Shares:         h.Shares,
				Price:          h.Price,
				CostPrice:      h.CostPrice,
				Value:          h.Value,
				Cost:           h.Cost,
				TotalDividends: h.TotalDividends,
				Date:           h.Date,
			})
		}
		if len(newHoldings) > 0 {
			if err := tx.Create(&newHoldings).Error; err != nil {
				return err
			}
		}

		// 4. Holding Lots
		newLots := make([]models.HoldingLot, 0, len(d.HoldingLots))
		for _, l := range d.HoldingLots {
			newID := uuid.New()
			lotIDMap[l.ID] = newID
			source := l.Source
			if source == "" {
				source = "trade"
			}
			newLots = append(newLots, models.HoldingLot{
				ID:         newID,
				HoldingID:  holdingIDMap[l.HoldingID],
				Type:       l.Type,
				Date:       l.Date,
				Shares:     l.Shares,
				CostPrice:  l.CostPrice,
				Cost:       l.Cost,
				ValueAdded: l.ValueAdded,
				Fee:        l.Fee,
				Source:     source,
			})
		}
		if len(newLots) > 0 {
			if err := tx.Create(&newLots).Error; err != nil {
				return err
			}
		}

		// 5. Available Funds
		newFunds := make([]models.AvailableFund, 0, len(d.AvailableFunds))
		for _, f := range d.AvailableFunds {
			newFunds = append(newFunds, models.AvailableFund{
				ID:          uuid.New(),
				UserID:      userID,
				PortfolioID: portfolioIDMap[f.PortfolioID],
				Currency:    strings.TrimSpace(f.Currency),
				Amount:      f.Amount,
			})
		}
		if len(newFunds) > 0 {
			if err := tx.Create(&newFunds).Error; err != nil {
				return err
			}
		}

		// 6. Fund Transactions
		newTxs := make([]models.FundTransaction, 0, len(d.FundTransactions))
		for _, ftx := range d.FundTransactions {
			newID := uuid.New()
			if ftx.ID != uuid.Nil() {
				txIDMap[ftx.ID] = newID
			}
			var targetPfID *uuid.UUID
			if ftx.TargetPortfolioID != nil {
				if mapped, ok := portfolioIDMap[*ftx.TargetPortfolioID]; ok {
					cp := mapped
					targetPfID = &cp
				}
			}
			var holdingID *uuid.UUID
			if ftx.HoldingID != nil {
				if mapped, ok := holdingIDMap[*ftx.HoldingID]; ok {
					cp := mapped
					holdingID = &cp
				}
			}
			newTxs = append(newTxs, models.FundTransaction{
				ID:                newID,
				UserID:            userID,
				PortfolioID:       portfolioIDMap[ftx.PortfolioID],
				Type:              ftx.Type,
				Amount:            ftx.Amount,
				Currency:          strings.TrimSpace(ftx.Currency),
				TargetPortfolioID: targetPfID,
				TargetAmount:      ftx.TargetAmount,
				TargetCurrency:    ftx.TargetCurrency,
				ExchangeRate:      ftx.ExchangeRate,
				HoldingID:         holdingID,
				Note:              ftx.Note,
				CreatedAt:         ftx.CreatedAt,
			})
		}
		if len(newTxs) > 0 {
			if err := tx.Create(&newTxs).Error; err != nil {
				return err
			}
		}

		// 7. Dividends
		newDividends := make([]models.Dividend, 0, len(d.Dividends))
		for _, dv := range d.Dividends {
			var lotID *uuid.UUID
			if dv.HoldingLotID != nil {
				if mapped, ok := lotIDMap[*dv.HoldingLotID]; ok {
					cp := mapped
					lotID = &cp
				}
			}
			fundTxID := uuid.Nil()
			if mapped, ok := txIDMap[dv.FundTxID]; ok {
				fundTxID = mapped
			}
			newDividends = append(newDividends, models.Dividend{
				ID:                uuid.New(),
				UserID:            userID,
				PortfolioID:       portfolioIDMap[dv.PortfolioID],
				HoldingID:         holdingIDMap[dv.HoldingID],
				Type:              dv.Type,
				GrossAmount:       dv.GrossAmount,
				TaxAmount:         dv.TaxAmount,
				NetAmount:         dv.NetAmount,
				Currency:          dv.Currency,
				PaymentDate:       dv.PaymentDate,
				SharesAtPayment:   dv.SharesAtPayment,
				ReinvestmentPrice: dv.ReinvestmentPrice,
				ReinvestedShares:  dv.ReinvestedShares,
				HoldingLotID:      lotID,
				FundTxID:          fundTxID,
				Note:              dv.Note,
				CreatedAt:         dv.CreatedAt,
				UpdatedAt:         dv.UpdatedAt,
			})
		}
		if len(newDividends) > 0 {
			if err := tx.Create(&newDividends).Error; err != nil {
				return err
			}
		}

		// 8. Portfolio Records
		newRecords := make([]models.PortfolioRecord, 0, len(d.Records))
		for _, r := range d.Records {
			source := r.Source
			if source == "" {
				source = "manual"
			}
			currency := r.Currency
			if currency == "" {
				currency = "CNY"
			}
			newRecords = append(newRecords, models.PortfolioRecord{
				ID:          uuid.New(),
				UserID:      userID,
				PortfolioID: portfolioIDMap[r.PortfolioID],
				Timestamp:   r.Timestamp,
				Assets:      r.Assets,
				Holdings:    r.Holdings,
				Total:       r.Total,
				Principal:   r.Principal,
				Currency:    currency,
				Source:      source,
			})
		}
		if len(newRecords) > 0 {
			if err := tx.Create(&newRecords).Error; err != nil {
				return err
			}
		}

		// 9. Settings
		newSettings := make([]models.Setting, 0, len(d.Settings))
		for _, st := range d.Settings {
			var pfID uuid.UUID
			if st.PortfolioID == uuid.Nil() {
				if mode == RestoreModeMerge && existingUserSettings[st.Key] {
					continue
				}
				pfID = uuid.Nil()
			} else {
				pfID = portfolioIDMap[st.PortfolioID]
			}
			newSettings = append(newSettings, models.Setting{
				Key:         st.Key,
				Value:       st.Value,
				UserID:      userID,
				PortfolioID: pfID,
			})
		}
		if len(newSettings) > 0 {
			if err := tx.Create(&newSettings).Error; err != nil {
				return err
			}
		}

		// 10. Tags
		newTags := make([]models.Tag, 0, len(d.Tags))
		for _, tg := range d.Tags {
			name, _ := models.ValidateTagName(tg.Name)
			groupName, _ := models.ValidateTagGroupName(tg.GroupName)
			color, _ := models.NormalizeTagColor(tg.Color)
			tk := strings.ToLower(groupName) + "\x00" + strings.ToLower(name)
			if mode == RestoreModeMerge {
				if existingID, ok := existingTagsByKey[tk]; ok {
					tagIDMap[tg.ID] = existingID
					continue
				}
			}
			newID := uuid.New()
			tagIDMap[tg.ID] = newID
			existingTagsByKey[tk] = newID
			newTags = append(newTags, models.Tag{
				ID:        newID,
				UserID:    userID,
				Name:      name,
				GroupName: groupName,
				Color:     color,
				SortOrder: tg.SortOrder,
				CreatedAt: tg.CreatedAt,
			})
		}
		if len(newTags) > 0 {
			if err := tx.Create(&newTags).Error; err != nil {
				return err
			}
		}

		// 11. Holding Tags
		newHoldingTags := make([]models.HoldingTag, 0, len(d.HoldingTags))
		seenHT := make(map[string]bool, len(d.HoldingTags))
		for _, ht := range d.HoldingTags {
			hid := holdingIDMap[ht.HoldingID]
			tid := tagIDMap[ht.TagID]
			if hid == uuid.Nil() || tid == uuid.Nil() {
				continue
			}
			k := hid.String() + "|" + tid.String()
			if seenHT[k] {
				continue
			}
			seenHT[k] = true
			newHoldingTags = append(newHoldingTags, models.HoldingTag{
				HoldingID: hid,
				TagID:     tid,
				CreatedAt: ht.CreatedAt,
			})
		}
		if len(newHoldingTags) > 0 {
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&newHoldingTags).Error; err != nil {
				return err
			}
		}

		// 12. Portfolio Tag Targets
		newTargets := make([]models.PortfolioTagTarget, 0, len(d.PortfolioTagTargets))
		seenTT := make(map[string]bool, len(d.PortfolioTagTargets))
		for _, tt := range d.PortfolioTagTargets {
			if tt.TargetPct.IsZero() {
				continue
			}
			pid := portfolioIDMap[tt.PortfolioID]
			tid := tagIDMap[tt.TagID]
			if pid == uuid.Nil() || tid == uuid.Nil() {
				continue
			}
			k := pid.String() + "|" + tid.String()
			if seenTT[k] {
				continue
			}
			seenTT[k] = true
			newTargets = append(newTargets, models.PortfolioTagTarget{
				PortfolioID: pid,
				TagID:       tid,
				UserID:      userID,
				TargetPct:   tt.TargetPct,
				UpdatedAt:   tt.UpdatedAt,
			})
		}
		if len(newTargets) > 0 {
			if err := tx.Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "portfolio_id"}, {Name: "tag_id"}},
				DoUpdates: clause.AssignmentColumns([]string{"target_pct", "updated_at"}),
			}).Create(&newTargets).Error; err != nil {
				return err
			}
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	result.RestoredPortfolioIDs = restoredPortfolioIDs
	result.RemovedSyncAccountIDs = removedSyncAccountIDs
	return result, nil
}
