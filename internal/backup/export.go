package backup

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"strings"
	"time"
	"uuid"

	"portfolio-management/models"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

var secretSettingKeys = map[string]bool{
	"telegramBotToken": true,
	"barkDeviceKey":    true,
}

var utf8BOM = []byte{0xEF, 0xBB, 0xBF}

// sanitizeCSVCell guards text cells against spreadsheet formula injection.
func sanitizeCSVCell(s string) string {
	if s == "" {
		return s
	}
	switch s[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + s
	default:
		return s
	}
}

func formatDate(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format("2006-01-02")
}

func formatDateTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(time.RFC3339)
}

// ExportUserBackup gathers all user-scoped records across the 9 portfolio tables into a versioned archive.
// Authentication records (User, WebAuthnCredential, WebAuthnSession) are deliberately excluded.
func ExportUserBackup(ctx context.Context, db *gorm.DB, userID uuid.UUID, username string, includeSecrets bool) (*BackupFile, error) {
	portfolios, err := gorm.G[models.Portfolio](db).Where("user_id = ?", userID).Order("is_default DESC, created_at ASC, id ASC").Find(ctx)
	if err != nil {
		return nil, err
	}
	accounts, err := gorm.G[models.Account](db).Where("user_id = ?", userID).Order("is_default DESC, created_at ASC, id ASC").Find(ctx)
	if err != nil {
		return nil, err
	}
	holdings, err := gorm.G[models.Holding](db).Where("user_id = ?", userID).Order("portfolio_id ASC, asset_id ASC, id ASC").Find(ctx)
	if err != nil {
		return nil, err
	}
	lots, err := gorm.G[models.HoldingLot](db).Where("holding_id IN (SELECT id FROM holdings WHERE user_id = ?)", userID).Order("date ASC, id ASC").Find(ctx)
	if err != nil {
		return nil, err
	}
	dividends, err := gorm.G[models.Dividend](db).Where("user_id = ?", userID).Order("payment_date ASC, id ASC").Find(ctx)
	if err != nil {
		return nil, err
	}
	funds, err := gorm.G[models.AvailableFund](db).Where("user_id = ?", userID).Order("portfolio_id ASC, currency ASC").Find(ctx)
	if err != nil {
		return nil, err
	}
	txs, err := gorm.G[models.FundTransaction](db).Where("user_id = ?", userID).Order("created_at ASC, id ASC").Find(ctx)
	if err != nil {
		return nil, err
	}
	records, err := gorm.G[models.PortfolioRecord](db).Where("user_id = ?", userID).Order("timestamp ASC, id ASC").Find(ctx)
	if err != nil {
		return nil, err
	}
	rawSettings, err := gorm.G[models.Setting](db).Where("user_id = ?", userID).Order(`portfolio_id ASC, "key" ASC`).Find(ctx)
	if err != nil {
		return nil, err
	}
	tags, err := gorm.G[models.Tag](db).Where("user_id = ?", userID).Find(ctx)
	if err != nil {
		return nil, err
	}
	models.SortTags(tags)
	holdingTags, err := gorm.G[models.HoldingTag](db).Where("holding_id IN (SELECT id FROM holdings WHERE user_id = ?)", userID).Find(ctx)
	if err != nil {
		return nil, err
	}
	tagTargets, err := gorm.G[models.PortfolioTagTarget](db).Where("user_id = ?", userID).Order("portfolio_id ASC, tag_id ASC").Find(ctx)
	if err != nil {
		return nil, err
	}

	settings := make([]models.Setting, 0, len(rawSettings))
	for _, st := range rawSettings {
		if !includeSecrets && secretSettingKeys[st.Key] {
			continue
		}
		settings = append(settings, st)
	}

	if portfolios == nil {
		portfolios = []models.Portfolio{}
	}
	if accounts == nil {
		accounts = []models.Account{}
	}
	if holdings == nil {
		holdings = []models.Holding{}
	}
	if lots == nil {
		lots = []models.HoldingLot{}
	}
	if dividends == nil {
		dividends = []models.Dividend{}
	}
	if funds == nil {
		funds = []models.AvailableFund{}
	}
	if txs == nil {
		txs = []models.FundTransaction{}
	}
	if records == nil {
		records = []models.PortfolioRecord{}
	}
	if tags == nil {
		tags = []models.Tag{}
	}
	if holdingTags == nil {
		holdingTags = []models.HoldingTag{}
	}
	if tagTargets == nil {
		tagTargets = []models.PortfolioTagTarget{}
	}

	return &BackupFile{
		Metadata: Metadata{
			FormatVersion:   FormatVersion,
			App:             AppName,
			ExportedAt:      time.Now().UTC(),
			Username:        username,
			IncludesSecrets: includeSecrets,
		},
		Data: BackupData{
			Portfolios:          portfolios,
			Accounts:            accounts,
			Holdings:            holdings,
			HoldingLots:         lots,
			Dividends:           dividends,
			AvailableFunds:      funds,
			FundTransactions:    txs,
			Records:             records,
			Settings:            settings,
			Tags:                tags,
			HoldingTags:         holdingTags,
			PortfolioTagTargets: tagTargets,
		},
	}, nil
}

// HoldingsCSVTemplate returns a UTF-8 BOM CSV template with header and example rows.
func HoldingsCSVTemplate() []byte {
	var buf bytes.Buffer
	buf.Write(utf8BOM)
	w := csv.NewWriter(&buf)
	_ = w.Write([]string{"资产大类", "代码", "名称", "市场", "账户", "币种", "份额", "现价", "成本单价", "市值", "净投入", "累计分红", "建仓日期"})
	_ = w.Write([]string{"股票", "510300.SH", "沪深300ETF", "CN", "", "CNY", "1000", "4.00", "3.80", "4000", "3800", "0", "2026-01-15"})
	_ = w.Write([]string{"现金", "", "货币基金", "", "", "CNY", "0", "0", "0", "5000", "5000", "0", "2026-02-01"})
	w.Flush()
	return buf.Bytes()
}

// ExportPortfolioCSV exports a portfolio dataset as UTF-8 BOM CSV with formula-injection protection.
func ExportPortfolioCSV(ctx context.Context, db *gorm.DB, userID, portfolioID uuid.UUID, kind string) (string, []byte, error) {
	dateTag := time.Now().Format("20060102")
	var buf bytes.Buffer
	buf.Write(utf8BOM)
	w := csv.NewWriter(&buf)

	loadAccountNames := func() (map[uuid.UUID]string, error) {
		accounts, err := gorm.G[models.Account](db).Where("user_id = ?", userID).Find(ctx)
		if err != nil {
			return nil, err
		}
		m := make(map[uuid.UUID]string, len(accounts))
		for _, a := range accounts {
			m[a.ID] = a.Name
		}
		return m, nil
	}

	switch strings.TrimSpace(kind) {
	case CSVKindHoldings:
		accNames, err := loadAccountNames()
		if err != nil {
			return "", nil, err
		}
		holdings, err := gorm.G[models.Holding](db).Where("portfolio_id = ?", portfolioID).Order("asset_id ASC, symbol ASC, name ASC, id ASC").Find(ctx)
		if err != nil {
			return "", nil, err
		}
		holdingIDs := make([]uuid.UUID, len(holdings))
		for i := range holdings {
			holdingIDs[i] = holdings[i].ID
		}
		tagsMap, err := models.LoadTagsByHoldingIDs(db.WithContext(ctx), holdingIDs)
		if err != nil {
			return "", nil, err
		}
		if err := w.Write([]string{"资产大类", "代码", "名称", "市场", "账户", "币种", "份额", "现价", "成本单价", "市值", "净投入", "累计分红", "建仓日期", "标签"}); err != nil {
			return "", nil, err
		}
		for _, h := range holdings {
			hTags := tagsMap[h.ID]
			tagLabels := make([]string, len(hTags))
			for i, tg := range hTags {
				tagLabels[i] = models.FormatTagCSVLabel(tg)
			}
			if err := w.Write([]string{
				models.AssetLabel(h.AssetId),
				sanitizeCSVCell(h.Symbol),
				sanitizeCSVCell(h.Name),
				sanitizeCSVCell(h.Market),
				sanitizeCSVCell(accNames[h.AccountID]),
				sanitizeCSVCell(h.Currency),
				h.Shares.String(),
				h.Price.String(),
				h.CostPrice.String(),
				h.Value.String(),
				h.Cost.String(),
				h.TotalDividends.String(),
				formatDate(h.Date),
				sanitizeCSVCell(strings.Join(tagLabels, ";")),
			}); err != nil {
				return "", nil, err
			}
		}
		w.Flush()
		return fmt.Sprintf("holdings-%s.csv", dateTag), buf.Bytes(), w.Error()

	case CSVKindLots:
		accNames, err := loadAccountNames()
		if err != nil {
			return "", nil, err
		}
		holdings, err := gorm.G[models.Holding](db).Where("portfolio_id = ?", portfolioID).Find(ctx)
		if err != nil {
			return "", nil, err
		}
		hMap := make(map[uuid.UUID]models.Holding, len(holdings))
		for _, h := range holdings {
			hMap[h.ID] = h
		}
		lots, err := gorm.G[models.HoldingLot](db).Where("holding_id IN (SELECT id FROM holdings WHERE portfolio_id = ?)", portfolioID).Order("date ASC, id ASC").Find(ctx)
		if err != nil {
			return "", nil, err
		}
		if err := w.Write([]string{"资产大类", "代码", "名称", "账户", "币种", "类型", "来源", "日期", "份额", "成本单价", "成本", "市值变动", "手续费"}); err != nil {
			return "", nil, err
		}
		for _, l := range lots {
			h := hMap[l.HoldingID]
			lotType := l.Type
			if lotType == "" {
				lotType = "buy"
			}
			source := l.Source
			if source == "" {
				source = "trade"
			}
			if err := w.Write([]string{
				models.AssetLabel(h.AssetId),
				sanitizeCSVCell(h.Symbol),
				sanitizeCSVCell(h.Name),
				sanitizeCSVCell(accNames[h.AccountID]),
				sanitizeCSVCell(h.Currency),
				sanitizeCSVCell(lotType),
				sanitizeCSVCell(source),
				formatDate(l.Date),
				l.Shares.String(),
				l.CostPrice.String(),
				l.Cost.String(),
				l.ValueAdded.String(),
				l.Fee.String(),
			}); err != nil {
				return "", nil, err
			}
		}
		w.Flush()
		return fmt.Sprintf("lots-%s.csv", dateTag), buf.Bytes(), w.Error()

	case CSVKindTransactions:
		txs, err := gorm.G[models.FundTransaction](db).Where("portfolio_id = ?", portfolioID).Order("created_at ASC, id ASC").Find(ctx)
		if err != nil {
			return "", nil, err
		}
		if err := w.Write([]string{"时间", "类型", "币种", "金额", "目标币种", "目标金额", "汇率", "备注"}); err != nil {
			return "", nil, err
		}
		for _, tx := range txs {
			if err := w.Write([]string{
				formatDateTime(tx.CreatedAt),
				sanitizeCSVCell(tx.Type),
				sanitizeCSVCell(tx.Currency),
				tx.Amount.String(),
				sanitizeCSVCell(tx.TargetCurrency),
				tx.TargetAmount.String(),
				tx.ExchangeRate.String(),
				sanitizeCSVCell(tx.Note),
			}); err != nil {
				return "", nil, err
			}
		}
		w.Flush()
		return fmt.Sprintf("transactions-%s.csv", dateTag), buf.Bytes(), w.Error()

	case CSVKindDividends:
		holdings, err := gorm.G[models.Holding](db).Where("portfolio_id = ?", portfolioID).Find(ctx)
		if err != nil {
			return "", nil, err
		}
		hMap := make(map[uuid.UUID]models.Holding, len(holdings))
		for _, h := range holdings {
			hMap[h.ID] = h
		}
		divs, err := gorm.G[models.Dividend](db).Where("portfolio_id = ?", portfolioID).Order("payment_date ASC, id ASC").Find(ctx)
		if err != nil {
			return "", nil, err
		}
		if err := w.Write([]string{"派息日", "代码", "名称", "类型", "币种", "税前金额", "税额", "净金额", "派息时份额", "再投资单价", "再投资份额", "备注"}); err != nil {
			return "", nil, err
		}
		for _, d := range divs {
			h := hMap[d.HoldingID]
			if err := w.Write([]string{
				formatDate(d.PaymentDate),
				sanitizeCSVCell(h.Symbol),
				sanitizeCSVCell(h.Name),
				sanitizeCSVCell(d.Type),
				sanitizeCSVCell(d.Currency),
				d.GrossAmount.String(),
				d.TaxAmount.String(),
				d.NetAmount.String(),
				d.SharesAtPayment.String(),
				d.ReinvestmentPrice.String(),
				d.ReinvestedShares.String(),
				sanitizeCSVCell(d.Note),
			}); err != nil {
				return "", nil, err
			}
		}
		w.Flush()
		return fmt.Sprintf("dividends-%s.csv", dateTag), buf.Bytes(), w.Error()

	case CSVKindRecords:
		records, err := gorm.G[models.PortfolioRecord](db).Where("portfolio_id = ?", portfolioID).Order("timestamp ASC, id ASC").Find(ctx)
		if err != nil {
			return "", nil, err
		}
		header := make([]string, 0, 5+len(models.AssetOrder))
		header = append(header, "时间", "来源", "币种", "总资产", "投入本金")
		for _, id := range models.AssetOrder {
			header = append(header, models.AssetLabel(id))
		}
		if err := w.Write(header); err != nil {
			return "", nil, err
		}
		getAsset := func(m models.AssetMapColumn, key string) string {
			if m == nil {
				return decimal.Zero.String()
			}
			v, ok := m[key]
			if !ok {
				return decimal.Zero.String()
			}
			return v.String()
		}
		for _, r := range records {
			source := r.Source
			if source == "" {
				source = "manual"
			}
			currency := r.Currency
			if currency == "" {
				currency = "CNY"
			}
			row := make([]string, 0, 5+len(models.AssetOrder))
			row = append(row,
				formatDateTime(r.Timestamp),
				sanitizeCSVCell(source),
				sanitizeCSVCell(currency),
				r.Total.String(),
				r.Principal.String(),
			)
			for _, id := range models.AssetOrder {
				row = append(row, getAsset(r.Assets, id))
			}
			if err := w.Write(row); err != nil {
				return "", nil, err
			}
		}
		w.Flush()
		return fmt.Sprintf("records-%s.csv", dateTag), buf.Bytes(), w.Error()

	default:
		return "", nil, &ValidationError{Message: "不支持的导出类型，可选 holdings/lots/transactions/dividends/records"}
	}
}
