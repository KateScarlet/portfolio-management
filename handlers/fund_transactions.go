package handlers

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"uuid"

	"portfolio-management/internal/marketsource"
	"portfolio-management/models"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/protocol/consts"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var currencyConversionTolerance = decimal.RequireFromString("0.01")

// calcAvailableFundsTotal sums all available funds for a user's portfolio converted to targetCurrency.
func calcAvailableFundsTotal(ctx context.Context, db *gorm.DB, userID, portfolioID uuid.UUID, targetCurrency string, router *marketsource.Router) (decimal.Decimal, error) {
	funds, err := gorm.G[models.AvailableFund](db).
		Where("user_id = ? AND portfolio_id = ?", userID, portfolioID).
		Find(ctx)
	if err != nil {
		return decimal.Zero, err
	}

	conv := router.NewRateConverter(userID, targetCurrency)
	total := decimal.Zero
	for _, f := range funds {
		amt, err := conv.Convert(f.Amount, f.Currency)
		if err != nil {
			return decimal.Zero, err
		}
		total = total.Add(amt)
	}
	return total, nil
}

func CalcPrincipal(db *gorm.DB, userID, portfolioID uuid.UUID, targetCurrency string, router *marketsource.Router) (decimal.Decimal, error) {
	return calcPrincipalWithSQL(db, userID, targetCurrency, router, `
		SELECT currency, COALESCE(SUM(amount), 0) AS amount
		FROM (
			SELECT currency,
			       CASE WHEN type = 'transfer_in' THEN amount WHEN type = 'transfer_out' THEN -amount ELSE 0 END AS amount
			FROM fund_transactions
			WHERE portfolio_id = ? AND type IN ('transfer_in', 'transfer_out')
			UNION ALL
			SELECT h.currency, h.cost AS amount
			FROM holdings h
			INNER JOIN accounts a ON a.id = h.account_id
			WHERE h.portfolio_id = ? AND a.management_type = ? AND h.cost != 0
		) t
		GROUP BY currency
	`, portfolioID, portfolioID, models.AccountManagementAPI)
}

func CalcPrincipalByUser(db *gorm.DB, userID uuid.UUID, targetCurrency string, router *marketsource.Router) (decimal.Decimal, error) {
	return calcPrincipalWithSQL(db, userID, targetCurrency, router, `
		SELECT currency, COALESCE(SUM(amount), 0) AS amount
		FROM (
			SELECT currency,
			       CASE WHEN type = 'transfer_in' THEN amount WHEN type = 'transfer_out' THEN -amount ELSE 0 END AS amount
			FROM fund_transactions
			WHERE user_id = ? AND type IN ('transfer_in', 'transfer_out')
			UNION ALL
			SELECT h.currency, h.cost AS amount
			FROM holdings h
			INNER JOIN accounts a ON a.id = h.account_id
			WHERE h.user_id = ? AND a.management_type = ? AND h.cost != 0
		) t
		GROUP BY currency
	`, userID, userID, models.AccountManagementAPI)
}

func calcPrincipalWithSQL(db *gorm.DB, userID uuid.UUID, targetCurrency string, router *marketsource.Router, sql string, args ...any) (decimal.Decimal, error) {
	type currencyTotal struct {
		Currency string          `gorm:"column:currency"`
		Amount   decimal.Decimal `gorm:"column:amount"`
	}
	var rows []currencyTotal
	if err := db.Raw(sql, args...).Scan(&rows).Error; err != nil {
		return decimal.Zero, err
	}

	conv := router.NewRateConverter(userID, targetCurrency)
	total := decimal.Zero
	for _, r := range rows {
		if r.Amount.IsZero() {
			continue
		}
		amt, err := conv.Convert(r.Amount, r.Currency)
		if err != nil {
			return decimal.Zero, err
		}
		total = total.Add(amt)
	}
	return total, nil
}

// GetFundPrincipal returns per-currency net external deposits (transfer_in - transfer_out)
// plus the net invested cost of API-managed holdings in the portfolio.
func GetFundPrincipal(db *gorm.DB) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		_, portfolioID, ok := requirePortfolioAccess(db, c)
		if !ok {
			return
		}

		type currencyTotal struct {
			Currency string          `gorm:"column:currency"`
			Amount   decimal.Decimal `gorm:"column:amount"`
		}
		var rows []currencyTotal
		err := db.WithContext(ctx).Raw(`
			SELECT currency, COALESCE(SUM(amount), 0) AS amount
			FROM (
				SELECT currency,
				       CASE WHEN type = 'transfer_in' THEN amount WHEN type = 'transfer_out' THEN -amount ELSE 0 END AS amount
				FROM fund_transactions
				WHERE portfolio_id = ? AND type IN ('transfer_in', 'transfer_out')
				UNION ALL
				SELECT h.currency, h.cost AS amount
				FROM holdings h
				INNER JOIN accounts a ON a.id = h.account_id
				WHERE h.portfolio_id = ? AND a.management_type = ? AND h.cost != 0
			) t
			GROUP BY currency
			ORDER BY currency ASC
		`, portfolioID, portfolioID, models.AccountManagementAPI).Scan(&rows).Error
		if err != nil {
			writeInternalError(c, err)
			return
		}

		result := make([]map[string]any, 0, len(rows))
		for _, r := range rows {
			if !r.Amount.IsZero() {
				result = append(result, map[string]any{
					"currency": r.Currency,
					"amount":   r.Amount,
				})
			}
		}
		c.JSON(consts.StatusOK, result)
	}
}

func ListFundTransactions(db *gorm.DB) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		_, portfolioID, ok := requirePortfolioAccess(db, c)
		if !ok {
			return
		}

		limit, offset, ok := parsePagination(c)
		if !ok {
			return
		}

		query := db.WithContext(ctx).Model(&models.FundTransaction{}).Where("portfolio_id = ?", portfolioID)
		if txType := c.Query("type"); txType != "" {
			query = query.Where("type = ?", txType)
		}

		var totalCount int64
		if err := query.Session(&gorm.Session{}).Count(&totalCount).Error; err != nil {
			writeInternalError(c, err)
			return
		}
		c.Header("X-Total-Count", strconv.FormatInt(totalCount, 10))

		findQuery := query.Order("created_at DESC")
		if limit > 0 {
			findQuery = findQuery.Limit(limit)
		}
		if offset > 0 {
			findQuery = findQuery.Offset(offset)
		}

		var transactions []models.FundTransaction
		if err := findQuery.Find(&transactions).Error; err != nil {
			writeInternalError(c, err)
			return
		}
		if transactions == nil {
			transactions = []models.FundTransaction{}
		}
		c.JSON(consts.StatusOK, transactions)
	}
}

func TransferIn(db *gorm.DB) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		user, portfolioID, ok := requirePortfolioAccess(db, c)
		if !ok {
			return
		}

		var body struct {
			Currency string          `json:"currency"`
			Amount   decimal.Decimal `json:"amount"`
			Note     string          `json:"note"`
		}
		if err := c.BindJSON(&body); err != nil {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if body.Currency == "" {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "currency 不能为空"})
			return
		}
		if !body.Amount.IsPositive() {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "金额必须大于0"})
			return
		}

		err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if err := addAvailableFund(tx, user.UserID, portfolioID, body.Currency, body.Amount); err != nil {
				return err
			}
			return tx.Create(&models.FundTransaction{
				ID:          uuid.New(),
				UserID:      user.UserID,
				PortfolioID: portfolioID,
				Type:        "transfer_in",
				Amount:      body.Amount,
				Currency:    body.Currency,
				Note:        body.Note,
			}).Error
		})
		if err != nil {
			writeHTTPError(c, err)
			return
		}

		c.JSON(consts.StatusCreated, map[string]string{"status": "ok"})
	}
}

func TransferOut(db *gorm.DB) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		user, portfolioID, ok := requirePortfolioAccess(db, c)
		if !ok {
			return
		}

		var body struct {
			Currency string          `json:"currency"`
			Amount   decimal.Decimal `json:"amount"`
			Note     string          `json:"note"`
		}
		if err := c.BindJSON(&body); err != nil {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if body.Currency == "" {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "currency 不能为空"})
			return
		}
		if !body.Amount.IsPositive() {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "金额必须大于0"})
			return
		}

		err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if err := deductAvailableFund(tx, user.UserID, portfolioID, body.Currency, body.Amount); err != nil {
				return err
			}
			return tx.Create(&models.FundTransaction{
				ID:          uuid.New(),
				UserID:      user.UserID,
				PortfolioID: portfolioID,
				Type:        "transfer_out",
				Amount:      body.Amount,
				Currency:    body.Currency,
				Note:        body.Note,
			}).Error
		})
		if err != nil {
			writeHTTPError(c, err)
			return
		}

		c.JSON(consts.StatusCreated, map[string]string{"status": "ok"})
	}
}

func TransferBetween(db *gorm.DB) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		user, portfolioID, ok := requirePortfolioAccess(db, c)
		if !ok {
			return
		}

		var body struct {
			Currency          string          `json:"currency"`
			Amount            decimal.Decimal `json:"amount"`
			TargetPortfolioID string          `json:"targetPortfolioId"`
			Note              string          `json:"note"`
		}
		if err := c.BindJSON(&body); err != nil {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if body.Currency == "" {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "currency 不能为空"})
			return
		}
		if !body.Amount.IsPositive() {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "金额必须大于0"})
			return
		}
		if body.TargetPortfolioID == "" {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "targetPortfolioId 不能为空"})
			return
		}
		targetPortfolioID, err := uuid.Parse(body.TargetPortfolioID)
		if err != nil {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "invalid target portfolio id"})
			return
		}
		if targetPortfolioID == portfolioID {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "不能划转到同一个组合"})
			return
		}
		ownsTarget, err := userOwnsPortfolio(db.WithContext(ctx), user.UserID, targetPortfolioID)
		if err != nil {
			slog.Error("failed to check target portfolio ownership", "error", err)
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": "数据库错误"})
			return
		}
		if !ownsTarget {
			c.JSON(consts.StatusForbidden, map[string]string{"error": "无权访问目标组合"})
			return
		}

		err = db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if err := lockAvailableFundsInOrder(tx, user.UserID, []fundLockKey{
				{portfolioID: portfolioID, currency: body.Currency},
				{portfolioID: targetPortfolioID, currency: body.Currency},
			}); err != nil {
				return err
			}
			if err := deductAvailableFund(tx, user.UserID, portfolioID, body.Currency, body.Amount); err != nil {
				return err
			}
			if err := addAvailableFund(tx, user.UserID, targetPortfolioID, body.Currency, body.Amount); err != nil {
				return err
			}

			if err := tx.Create(&models.FundTransaction{
				ID:                uuid.New(),
				UserID:            user.UserID,
				PortfolioID:       portfolioID,
				Type:              "transfer_out",
				Amount:            body.Amount,
				Currency:          body.Currency,
				TargetPortfolioID: &targetPortfolioID,
				Note:              body.Note,
			}).Error; err != nil {
				return err
			}
			return tx.Create(&models.FundTransaction{
				ID:                uuid.New(),
				UserID:            user.UserID,
				PortfolioID:       targetPortfolioID,
				Type:              "transfer_in",
				Amount:            body.Amount,
				Currency:          body.Currency,
				TargetPortfolioID: &portfolioID,
				Note:              "从其他组合划转转入",
			}).Error
		})
		if err != nil {
			writeHTTPError(c, err)
			return
		}

		c.JSON(consts.StatusCreated, map[string]string{"status": "ok"})
	}
}

func ConvertCurrency(db *gorm.DB) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		user, portfolioID, ok := requirePortfolioAccess(db, c)
		if !ok {
			return
		}

		var body struct {
			FromCurrency string          `json:"fromCurrency"`
			ToCurrency   string          `json:"toCurrency"`
			FromAmount   decimal.Decimal `json:"fromAmount"`
			ToAmount     decimal.Decimal `json:"toAmount"`
			ExchangeRate decimal.Decimal `json:"exchangeRate"`
		}
		if err := c.BindJSON(&body); err != nil {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if body.FromCurrency == "" || body.ToCurrency == "" {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "fromCurrency 和 toCurrency 不能为空"})
			return
		}
		if body.FromCurrency == body.ToCurrency {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "源币种和目标币种不能相同"})
			return
		}
		if !body.FromAmount.IsPositive() {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "fromAmount 必须大于0"})
			return
		}
		if !body.ToAmount.IsPositive() {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "toAmount 必须大于0"})
			return
		}
		if !body.ExchangeRate.IsPositive() {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "exchangeRate 必须大于0"})
			return
		}
		expectedTo := body.FromAmount.Mul(body.ExchangeRate)
		if expectedTo.Sub(body.ToAmount).Abs().GreaterThan(currencyConversionTolerance) {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "汇率与金额不一致"})
			return
		}

		err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if err := lockAvailableFundsInOrder(tx, user.UserID, []fundLockKey{
				{portfolioID: portfolioID, currency: body.FromCurrency},
				{portfolioID: portfolioID, currency: body.ToCurrency},
			}); err != nil {
				return err
			}
			if err := deductAvailableFund(tx, user.UserID, portfolioID, body.FromCurrency, body.FromAmount); err != nil {
				return err
			}
			if err := addAvailableFund(tx, user.UserID, portfolioID, body.ToCurrency, body.ToAmount); err != nil {
				return err
			}
			return tx.Create(&models.FundTransaction{
				ID:             uuid.New(),
				UserID:         user.UserID,
				PortfolioID:    portfolioID,
				Type:           "convert",
				Amount:         body.FromAmount,
				Currency:       body.FromCurrency,
				TargetAmount:   body.ToAmount,
				TargetCurrency: body.ToCurrency,
				ExchangeRate:   body.ExchangeRate,
			}).Error
		})
		if err != nil {
			writeHTTPError(c, err)
			return
		}

		c.JSON(consts.StatusCreated, map[string]string{"status": "ok"})
	}
}

type fundLockKey struct {
	portfolioID uuid.UUID
	currency    string
}

func lockAvailableFundsInOrder(tx *gorm.DB, userID uuid.UUID, keys []fundLockKey) error {
	slices.SortFunc(keys, func(a, b fundLockKey) int {
		if c := strings.Compare(a.portfolioID.String(), b.portfolioID.String()); c != 0 {
			return c
		}
		return strings.Compare(a.currency, b.currency)
	})
	for i, k := range keys {
		if i > 0 && keys[i] == keys[i-1] {
			continue
		}
		var rows []models.AvailableFund
		err := tx.Model(&models.AvailableFund{}).
			Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("user_id = ? AND portfolio_id = ? AND currency = ?", userID, k.portfolioID, k.currency).
			Select("id").
			Find(&rows).Error
		if err != nil {
			return err
		}
	}
	return nil
}

func addAvailableFund(tx *gorm.DB, userID, portfolioID uuid.UUID, currency string, amount decimal.Decimal) error {
	_, err := addAvailableFundReturningBalance(tx, userID, portfolioID, currency, amount)
	return err
}

func addAvailableFundReturningBalance(tx *gorm.DB, userID, portfolioID uuid.UUID, currency string, amount decimal.Decimal) (decimal.Decimal, error) {
	fund := models.AvailableFund{
		ID:          uuid.New(),
		UserID:      userID,
		PortfolioID: portfolioID,
		Currency:    currency,
		Amount:      amount,
	}
	err := tx.Clauses(
		clause.OnConflict{
			Columns: []clause.Column{{Name: "user_id"}, {Name: "portfolio_id"}, {Name: "currency"}},
			DoUpdates: clause.Assignments(map[string]any{
				"amount": gorm.Expr("available_funds.amount + EXCLUDED.amount"),
			}),
		},
		clause.Returning{Columns: []clause.Column{{Name: "amount"}}},
	).Create(&fund).Error
	return fund.Amount, err
}

func deductAvailableFund(tx *gorm.DB, userID, portfolioID uuid.UUID, currency string, amount decimal.Decimal) error {
	result := tx.Model(&models.AvailableFund{}).
		Where("user_id = ? AND portfolio_id = ? AND currency = ?", userID, portfolioID, currency).
		Where("amount >= ?", amount).
		UpdateColumn("amount", gorm.Expr("amount - ?", amount))
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 1 {
		return nil
	}

	var fund models.AvailableFund
	err := tx.Where("user_id = ? AND portfolio_id = ? AND currency = ?", userID, portfolioID, currency).First(&fund).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return &httpError{status: consts.StatusBadRequest, msg: "可用资金不足: " + currency + " 余额为 0"}
	}
	if err != nil {
		return err
	}
	return &httpError{status: consts.StatusBadRequest, msg: "可用资金不足: " + currency + " 可用 " + fund.Amount.StringFixed(2) + ", 需要 " + amount.StringFixed(2)}
}
