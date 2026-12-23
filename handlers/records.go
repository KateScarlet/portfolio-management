package handlers

import (
	"context"
	"strconv"
	"time"
	"uuid"

	"portfolio-management/internal/marketsource"
	"portfolio-management/models"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/protocol/consts"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

func ListRecords(db *gorm.DB) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		_, portfolioID, ok := requirePortfolioAccess(db, c)
		if !ok {
			return
		}

		limit, offset, ok := parsePagination(c)
		if !ok {
			return
		}

		var totalCount int64
		if err := db.Model(&models.PortfolioRecord{}).Where("portfolio_id = ?", portfolioID).Count(&totalCount).Error; err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		c.Header("X-Total-Count", strconv.FormatInt(totalCount, 10))

		query := db.Where("portfolio_id = ?", portfolioID).Order("timestamp DESC")
		if limit > 0 {
			query = query.Limit(limit)
		}
		if offset > 0 {
			query = query.Offset(offset)
		}

		var records []models.PortfolioRecord
		if err := query.Find(&records).Error; err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if records == nil {
			records = []models.PortfolioRecord{}
		}
		c.JSON(consts.StatusOK, records)
	}
}

func CreateRecord(db *gorm.DB, router *marketsource.Router) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		user, portfolioID, ok := requirePortfolioAccess(db, c)
		if !ok {
			return
		}

		holdings, err := gorm.G[models.Holding](db).Where("portfolio_id = ?", portfolioID).Find(ctx)
		if err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		displayCurrency := c.Query("currency")
		if displayCurrency == "" {
			displayCurrency = "CNY"
		}

		// Snapshot holdings in their original currencies
		snapshotHoldings := make(models.HoldingSnapshotColumn, 0, len(holdings))
		for i := range holdings {
			if holdings[i].Value.IsPositive() {
				snapshotHoldings = append(snapshotHoldings, models.HoldingSnapshot{
					AssetId:   holdings[i].AssetId,
					Symbol:    holdings[i].Symbol,
					Name:      holdings[i].Name,
					Currency:  holdings[i].Currency,
					Shares:    holdings[i].Shares,
					Price:     holdings[i].Price,
					CostPrice: holdings[i].CostPrice,
					Value:     holdings[i].Value,
					Cost:      holdings[i].Cost,
				})
			}
		}

		// Load lots for currency conversion
		holdingIDs := make([]uuid.UUID, len(holdings))
		for i := range holdings {
			holdingIDs[i] = holdings[i].ID
		}
		lotsMap, err := models.LoadLotsByHoldingIDs(db, holdingIDs)
		if err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		// Deep copy lots for summary computation (convertHoldingsCurrency mutates in-place)
		convertedLotsMap := make(map[uuid.UUID][]models.HoldingLot, len(lotsMap))
		for k, lots := range lotsMap {
			cp := make([]models.HoldingLot, len(lots))
			copy(cp, lots)
			convertedLotsMap[k] = cp
		}

		convertedHoldings := make([]models.Holding, len(holdings))
		copy(convertedHoldings, holdings)
		if err := convertHoldingsCurrency(convertedHoldings, convertedLotsMap, displayCurrency, router, user.UserID); err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		assets := models.AssetMapColumn{"stocks": decimal.Zero, "bonds": decimal.Zero, "cash": decimal.Zero, "commodities": decimal.Zero}
		total := decimal.Zero
		for i := range convertedHoldings {
			assets[convertedHoldings[i].AssetId] = assets[convertedHoldings[i].AssetId].Add(convertedHoldings[i].Value)
			total = total.Add(convertedHoldings[i].Value)
		}

		fundsTotal, err := calcAvailableFundsTotal(ctx, db, user.UserID, portfolioID, displayCurrency, router)
		if err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		total = total.Add(fundsTotal)

		if total.IsZero() {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "没有数据可记录"})
			return
		}

		principal, err := CalcPrincipal(db, user.UserID, portfolioID, displayCurrency, router)
		if err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		record := models.PortfolioRecord{
			ID:          uuid.New(),
			UserID:      user.UserID,
			PortfolioID: portfolioID,
			Timestamp:   time.Now(),
			Assets:      assets,
			Holdings:    snapshotHoldings,
			Total:       total,
			Principal:   principal,
			Currency:    displayCurrency,
		}

		if err := gorm.G[models.PortfolioRecord](db).Create(ctx, &record); err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		c.JSON(consts.StatusCreated, record)
	}
}

func DeleteRecord(db *gorm.DB) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		_, portfolioID, ok := requirePortfolioAccess(db, c)
		if !ok {
			return
		}

		id, err := uuid.Parse(c.Param("id"))
		if err != nil {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "无效的记录ID"})
			return
		}
		rows, err := gorm.G[models.PortfolioRecord](db).Where("portfolio_id = ? AND id = ?", portfolioID, id).Delete(ctx)
		if err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if rows == 0 {
			c.JSON(consts.StatusNotFound, map[string]string{"error": "记录不存在"})
			return
		}
		c.JSON(consts.StatusOK, map[string]bool{"success": true})
	}
}
