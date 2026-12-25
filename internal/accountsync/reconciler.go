package accountsync

import (
	"context"
	"fmt"
	"strings"
	"time"
	"uuid"

	"portfolio-management/internal/marketsource"
	"portfolio-management/models"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ReconcileResult summarizes the database changes performed by a sync run.
type ReconcileResult struct {
	Created        int      `json:"created"`
	Updated        int      `json:"updated"`
	Cleared        int      `json:"cleared"`
	TradesAdded    int      `json:"tradesAdded"`
	DividendsAdded int      `json:"dividendsAdded"`
	Partial        bool     `json:"partial,omitempty"`
	Warnings       []string `json:"warnings,omitempty"`
}

const (
	apiSyncLotSource          = "api_sync"
	apiCostOverrideLotSource  = "api_cost_override"
	dividendReinvestLotSource = "dividend_reinvest"
)

func isManagedSnapshotSource(src string) bool {
	return src == apiSyncLotSource || src == apiCostOverrideLotSource
}

func holdingKey(symbol, name, assetId string) string {
	if symbol != "" {
		return "S|" + strings.ToUpper(symbol)
	}
	return "M|" + name + "|" + assetId
}

func normalizePositionIdentity(symbol, name, market, assetID, currency string) (string, string, string, string, string) {
	symbol = strings.TrimSpace(symbol)
	market = strings.ToUpper(strings.TrimSpace(market))
	if symbol != "" && market != "" {
		symbol = marketsource.NormalizeSymbol(symbol, market)
	}
	if assetID == "" {
		assetID = models.AssetStocks
	}
	currency = strings.ToUpper(strings.TrimSpace(currency))
	if currency == "" {
		currency = "USD"
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = symbol
	}
	return symbol, name, market, assetID, currency
}

// computeSharesAtDate estimates shares held as of payDate from reconciled lots,
// falling back to the freshly reconciled current shares when historical lot dates
// are unavailable (e.g. snapshot-only holdings dated at sync time).
func computeSharesAtDate(lots []models.HoldingLot, payDate time.Time, fallbackShares decimal.Decimal) decimal.Decimal {
	if !payDate.IsZero() && len(lots) > 0 {
		sharesAtDate := decimal.Zero
		for _, l := range lots {
			if l.Date.IsZero() || !l.Date.After(payDate) {
				if l.Type == "sell" {
					sharesAtDate = sharesAtDate.Sub(l.Shares)
				} else {
					sharesAtDate = sharesAtDate.Add(l.Shares)
				}
			}
		}
		if sharesAtDate.IsPositive() {
			return sharesAtDate
		}
	}
	if fallbackShares.IsPositive() {
		return fallbackShares
	}
	return decimal.Zero
}

// Reconcile applies a normalized SyncPayload to holdings, lots, and dividend events
// belonging to an API-managed account inside its own database transaction.
func Reconcile(ctx context.Context, db *gorm.DB, cfg models.AccountSyncConfig, payload *SyncPayload) (*ReconcileResult, error) {
	if payload == nil {
		return &ReconcileResult{}, nil
	}

	var res *ReconcileResult
	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		res, err = ReconcileTx(tx, cfg, payload)
		return err
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

func isRawHoldingDisplayName(name, symbol string) bool {
	trimmed := strings.TrimSpace(name)
	if base, ok := strings.CutSuffix(trimmed, "（含代币化）"); ok {
		trimmed = strings.TrimSpace(base)
	}
	return marketsource.IsRawSymbolName(trimmed, symbol)
}

// ReconcileTx applies a normalized SyncPayload inside an existing database transaction
// so callers can atomically persist holdings alongside sync status, cursor, and rotated credentials.
func ReconcileTx(tx *gorm.DB, cfg models.AccountSyncConfig, payload *SyncPayload) (*ReconcileResult, error) {
	if payload == nil {
		return &ReconcileResult{}, nil
	}

	res := &ReconcileResult{
		Partial:  payload.PartialSnapshot,
		Warnings: append([]string(nil), payload.Warnings...),
	}
	now := time.Now()

	err := func() error {
		var existing []models.Holding
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("user_id = ? AND account_id = ?", cfg.UserID, cfg.AccountID).
			Find(&existing).Error; err != nil {
			return err
		}

		byKey := make(map[string]*models.Holding, len(existing))
		existingIDs := make([]uuid.UUID, 0, len(existing))
		for i := range existing {
			byKey[holdingKey(existing[i].Symbol, existing[i].Name, existing[i].AssetId)] = &existing[i]
			existingIDs = append(existingIDs, existing[i].ID)
		}
		cashDividendsByHoldingID, err := models.LoadCashDividendsByHoldingIDs(tx, existingIDs)
		if err != nil {
			return err
		}

		dirtyKeys := make(map[string]bool)
		ensureHolding := func(symbol, name, market, assetID, currency string, price decimal.Decimal, date time.Time, fromLivePosition bool) (*models.Holding, string, bool, error) {
			symbol, name, market, assetID, currency = normalizePositionIdentity(symbol, name, market, assetID, currency)
			key := holdingKey(symbol, name, assetID)
			if h, ok := byKey[key]; ok {
				if name != "" {
					prevName := h.Name
					existingRaw := isRawHoldingDisplayName(h.Name, h.Symbol)
					incomingRaw := isRawHoldingDisplayName(name, h.Symbol)
					if existingRaw {
						if !incomingRaw || h.Name == "" {
							h.Name = name
						}
					} else if fromLivePosition && !incomingRaw {
						h.Name = name
					}
					if h.Name != prevName {
						dirtyKeys[key] = true
					}
				}
				if market != "" {
					h.Market = market
				}
				if currency != "" {
					h.Currency = currency
				}
				if price.IsPositive() && (fromLivePosition || !h.Price.IsPositive()) {
					h.Price = price
				}
				return h, key, false, nil
			}
			if date.IsZero() {
				date = now
			}
			newHolding := &models.Holding{
				ID:          uuid.New(),
				UserID:      cfg.UserID,
				PortfolioID: cfg.TargetPortfolioID,
				AccountID:   cfg.AccountID,
				AssetId:     assetID,
				Symbol:      symbol,
				Name:        name,
				Market:      market,
				Currency:    currency,
				Price:       price,
				Date:        date,
			}
			if err := tx.Create(newHolding).Error; err != nil {
				return nil, "", false, fmt.Errorf("create synced holding %s: %w", symbol, err)
			}
			byKey[key] = newHolding
			return newHolding, key, true, nil
		}

		posByKey := make(map[string]SyncedPosition, len(payload.Positions))
		createdKeys := make(map[string]bool)

		// 1. Ensure holdings for all live positions.
		for _, rawPos := range payload.Positions {
			if !rawPos.Shares.IsPositive() {
				continue
			}
			sym, name, market, assetID, currency := normalizePositionIdentity(
				rawPos.Symbol, rawPos.Name, rawPos.Market, rawPos.AssetId, rawPos.Currency,
			)
			pos := rawPos
			pos.Symbol = sym
			pos.Name = name
			pos.Market = market
			pos.AssetId = assetID
			pos.Currency = currency

			_, key, created, err := ensureHolding(sym, name, market, assetID, currency, pos.Price, now, true)
			if err != nil {
				return err
			}
			posByKey[key] = pos
			if created {
				createdKeys[key] = true
			}
		}

		// 2. Idempotently insert synced trades into holding_lots.
		tradesByKey := make(map[string][]SyncedTrade)
		for _, tr := range payload.Trades {
			extID := strings.TrimSpace(tr.ExternalID)
			if extID == "" || !tr.Shares.IsPositive() {
				continue
			}
			tradeType := strings.ToLower(strings.TrimSpace(tr.Type))
			if tradeType != "buy" && tradeType != "sell" {
				continue
			}
			sym, name, market, assetID, currency := normalizePositionIdentity(
				tr.Symbol, tr.Name, tr.Market, tr.AssetId, tr.Currency,
			)
			_, key, created, err := ensureHolding(sym, name, market, assetID, currency, tr.Price, tr.Date, false)
			if err != nil {
				return err
			}
			if created {
				createdKeys[key] = true
			}
			tr.ExternalID = extID
			tr.Type = tradeType
			tr.Symbol = sym
			tr.Name = name
			tr.Market = market
			tr.AssetId = assetID
			tr.Currency = currency
			tradesByKey[key] = append(tradesByKey[key], tr)
		}

		for key, trades := range tradesByKey {
			h := byKey[key]
			lots, err := models.LoadLots(tx, h.ID)
			if err != nil {
				return err
			}
			existingByExt := make(map[string]models.HoldingLot, len(lots))
			for _, l := range lots {
				if l.ExternalID != "" {
					existingByExt[l.ExternalID] = l
				}
			}
			for _, tr := range trades {
				lotSource := apiSyncLotSource
				if tr.Type == "buy" && strings.EqualFold(strings.TrimSpace(tr.Source), dividendReinvestLotSource) {
					lotSource = dividendReinvestLotSource
				}
				if prev, exists := existingByExt[tr.ExternalID]; exists {
					if prev.Source == apiSyncLotSource && lotSource == dividendReinvestLotSource {
						if err := tx.Model(&models.HoldingLot{}).
							Where("id = ?", prev.ID).
							Update("source", lotSource).Error; err != nil {
							return fmt.Errorf("upgrade synced trade lot source %s: %w", tr.ExternalID, err)
						}
						prev.Source = lotSource
						existingByExt[tr.ExternalID] = prev
						dirtyKeys[key] = true
					}
					continue
				}
				lotDate := tr.Date
				if lotDate.IsZero() {
					lotDate = now
				}
				gross := tr.Shares.Mul(tr.Price)
				fee := tr.Fee
				if fee.IsNegative() {
					fee = decimal.Zero
				}
				lot := models.HoldingLot{
					ID:         uuid.New(),
					HoldingID:  h.ID,
					Type:       tr.Type,
					Date:       lotDate,
					Shares:     tr.Shares,
					CostPrice:  tr.Price,
					Cost:       gross,
					ValueAdded: gross,
					Fee:        fee,
					Source:     lotSource,
					ExternalID: tr.ExternalID,
				}
				if err := models.CreateLot(tx, &lot); err != nil {
					return fmt.Errorf("create synced trade lot %s: %w", tr.ExternalID, err)
				}
				existingByExt[tr.ExternalID] = lot
				res.TradesAdded++
				dirtyKeys[key] = true
			}
		}

		// 3. Reconcile lots against live snapshot positions while preserving tracked trade lots.
		processedKeys := make(map[string]bool, len(posByKey)+len(dirtyKeys))
		for key, pos := range posByKey {
			h := byKey[key]
			lots, err := models.LoadLots(tx, h.ID)
			if err != nil {
				return err
			}

			fallbackCostPrice := pos.CostPrice
			if !fallbackCostPrice.IsPositive() {
				fallbackCostPrice = pos.Price
			}
			lotValue := pos.Shares.Mul(pos.Price)

			var trackedLots []models.HoldingLot
			var snapshotLots []models.HoldingLot
			for _, l := range lots {
				if l.ExternalID != "" {
					trackedLots = append(trackedLots, l)
				} else {
					snapshotLots = append(snapshotLots, l)
				}
			}

			// Preserve existing opening/snapshot cost basis (especially manual overrides)
			// so subsequent syncs never drift opening cost to the latest market price.
			existingCostPrice := decimal.Zero
			existingOverride := false
			for _, sl := range snapshotLots {
				if sl.Source == apiCostOverrideLotSource {
					existingOverride = true
					existingCostPrice = sl.CostPrice
					break
				}
				if !existingCostPrice.IsPositive() && sl.CostPrice.IsPositive() {
					existingCostPrice = sl.CostPrice
				}
			}

			resolveOpeningCost := func() (decimal.Decimal, string) {
				if existingOverride {
					return existingCostPrice, apiCostOverrideLotSource
				}
				if pos.CostPrice.IsPositive() {
					// Authoritative cost basis supplied by the broker (e.g. Schwab averagePrice).
					return pos.CostPrice, apiSyncLotSource
				}
				if existingCostPrice.IsPositive() {
					return existingCostPrice, apiSyncLotSource
				}
				return fallbackCostPrice, apiSyncLotSource
			}

			if len(trackedLots) == 0 {
				// Pure snapshot holding (no external-ID trade lots).
				resolvedCost, resolvedSource := resolveOpeningCost()
				if len(snapshotLots) == 1 && isManagedSnapshotSource(snapshotLots[0].Source) {
					snapshotLots[0].Shares = pos.Shares
					snapshotLots[0].CostPrice = resolvedCost
					snapshotLots[0].Source = resolvedSource
					snapshotLots[0].Cost = pos.Shares.Mul(resolvedCost)
					snapshotLots[0].ValueAdded = lotValue
					if err := tx.Save(&snapshotLots[0]).Error; err != nil {
						return err
					}
					lots = snapshotLots
				} else if len(lots) == 0 || !h.Shares.Equal(pos.Shares) {
					syncLot := models.HoldingLot{
						ID:         uuid.New(),
						HoldingID:  h.ID,
						Type:       "buy",
						Date:       now,
						Shares:     pos.Shares,
						CostPrice:  resolvedCost,
						Cost:       pos.Shares.Mul(resolvedCost),
						ValueAdded: lotValue,
						Fee:        decimal.Zero,
						Source:     resolvedSource,
					}
					if err := models.ReplaceLots(tx, h.ID, []models.HoldingLot{syncLot}); err != nil {
						return err
					}
					lots = []models.HoldingLot{syncLot}
				}
			} else {
				// Hybrid mode: preserve all tracked trade lots and maintain an optional balancing
				// lot in place when tracked net shares differ from the live balance
				// (e.g. pre-lookback opening balance or untracked outflow/split).
				trackedNet := decimal.Zero
				earliestDate := now
				latestDate := now
				for i, l := range trackedLots {
					if i == 0 || l.Date.Before(earliestDate) {
						earliestDate = l.Date
					}
					if i == 0 || l.Date.After(latestDate) {
						latestDate = l.Date
					}
					if l.Type == "sell" {
						trackedNet = trackedNet.Sub(l.Shares)
					} else {
						trackedNet = trackedNet.Add(l.Shares)
					}
				}

				allLots := append([]models.HoldingLot(nil), trackedLots...)
				diff := pos.Shares.Sub(trackedNet)
				if diff.IsZero() {
					for _, sl := range snapshotLots {
						if err := tx.Delete(&models.HoldingLot{}, "id = ?", sl.ID).Error; err != nil {
							return err
						}
					}
				} else {
					balType := "buy"
					balShares := diff
					balDate := earliestDate.Add(-time.Second)
					if diff.IsNegative() {
						// Tracked buys exceed current holdings: place balancing sell AFTER
						// all tracked trades so RecalcSellLotCosts computes proportional cost
						// instead of zero.
						balType = "sell"
						balShares = diff.Abs()
						balDate = latestDate.Add(time.Second)
					}
					balCostPrice, balSource := resolveOpeningCost()

					if len(snapshotLots) == 1 && snapshotLots[0].Type == balType && isManagedSnapshotSource(snapshotLots[0].Source) {
						snapshotLots[0].Date = balDate
						snapshotLots[0].Shares = balShares
						snapshotLots[0].CostPrice = balCostPrice
						snapshotLots[0].Cost = balShares.Mul(balCostPrice)
						snapshotLots[0].ValueAdded = balShares.Mul(pos.Price)
						snapshotLots[0].Source = balSource
						if err := tx.Save(&snapshotLots[0]).Error; err != nil {
							return err
						}
						allLots = append(allLots, snapshotLots[0])
					} else {
						for _, sl := range snapshotLots {
							if err := tx.Delete(&models.HoldingLot{}, "id = ?", sl.ID).Error; err != nil {
								return err
							}
						}
						balLot := models.HoldingLot{
							ID:         uuid.New(),
							HoldingID:  h.ID,
							Type:       balType,
							Date:       balDate,
							Shares:     balShares,
							CostPrice:  balCostPrice,
							Cost:       balShares.Mul(balCostPrice),
							ValueAdded: balShares.Mul(pos.Price),
							Fee:        decimal.Zero,
							Source:     balSource,
						}
						if err := models.CreateLot(tx, &balLot); err != nil {
							return err
						}
						allLots = append(allLots, balLot)
					}
				}

				changed := models.RecalcSellLotCosts(h.Symbol, allLots, uuid.Nil())
				for i := range changed {
					if err := tx.Model(&models.HoldingLot{}).
						Where("id = ?", changed[i].ID).
						Update("cost", changed[i].Cost).Error; err != nil {
						return err
					}
				}
				lots = allLots
			}

			models.RecalcFromLotsWithCashDividends(h, lots, cashDividendsByHoldingID[h.ID])
			if err := tx.Save(h).Error; err != nil {
				return err
			}
			if createdKeys[key] {
				res.Created++
			} else {
				res.Updated++
			}
			processedKeys[key] = true
			delete(dirtyKeys, key)
		}

		// 4. Recalculate holdings that only received trades (e.g. sold-out positions).
		for key := range dirtyKeys {
			h := byKey[key]
			lots, err := models.LoadLots(tx, h.ID)
			if err != nil {
				return err
			}
			changed := models.RecalcSellLotCosts(h.Symbol, lots, uuid.Nil())
			for i := range changed {
				if err := tx.Model(&models.HoldingLot{}).
					Where("id = ?", changed[i].ID).
					Update("cost", changed[i].Cost).Error; err != nil {
					return err
				}
			}
			models.RecalcFromLotsWithCashDividends(h, lots, cashDividendsByHoldingID[h.ID])
			if err := tx.Save(h).Error; err != nil {
				return err
			}
			if createdKeys[key] {
				res.Created++
			} else {
				res.Updated++
			}
			processedKeys[key] = true
		}

		// 5. Zero out vanished holdings that no longer exist on the remote account.
		// Skip destructive zeroing whenever the provider reports a partial snapshot so
		// upstream sub-endpoint failures cannot wipe out existing holdings.
		// When SyncedMarkets is populated, only clean up holdings within those markets.
		if !payload.PartialSnapshot {
			var syncedMarketSet map[string]bool
			if len(payload.SyncedMarkets) > 0 {
				syncedMarketSet = make(map[string]bool, len(payload.SyncedMarkets))
				for _, m := range payload.SyncedMarkets {
					if upper := strings.ToUpper(strings.TrimSpace(m)); upper != "" {
						syncedMarketSet[upper] = true
					}
				}
			}
			for key, h := range byKey {
				if _, inPos := posByKey[key]; inPos || h.Shares.IsZero() {
					continue
				}
				if len(syncedMarketSet) > 0 && !syncedMarketSet[strings.ToUpper(strings.TrimSpace(h.Market))] {
					continue
				}
				lots, err := models.LoadLots(tx, h.ID)
				if err != nil {
					return err
				}
				var trackedLots []models.HoldingLot
				var snapshotLots []models.HoldingLot
				for _, l := range lots {
					if l.ExternalID != "" {
						trackedLots = append(trackedLots, l)
					} else {
						snapshotLots = append(snapshotLots, l)
					}
				}
				if len(trackedLots) == 0 {
					if err := models.ReplaceLots(tx, h.ID, []models.HoldingLot{}); err != nil {
						return err
					}
					models.RecalcFromLotsWithCashDividends(h, nil, cashDividendsByHoldingID[h.ID])
					if err := tx.Save(h).Error; err != nil {
						return err
					}
					res.Cleared++
					continue
				}

				// Preserve tracked trade lots for audit/dedup while balancing net shares to 0.
				trackedNet := decimal.Zero
				earliestDate := now
				latestDate := now
				for i, l := range trackedLots {
					if i == 0 || l.Date.Before(earliestDate) {
						earliestDate = l.Date
					}
					if i == 0 || l.Date.After(latestDate) {
						latestDate = l.Date
					}
					if l.Type == "sell" {
						trackedNet = trackedNet.Sub(l.Shares)
					} else {
						trackedNet = trackedNet.Add(l.Shares)
					}
				}
				for _, sl := range snapshotLots {
					if err := tx.Delete(&models.HoldingLot{}, "id = ?", sl.ID).Error; err != nil {
						return err
					}
				}
				allLots := append([]models.HoldingLot(nil), trackedLots...)
				diff := trackedNet.Neg()
				if !diff.IsZero() {
					balType := "sell"
					balShares := diff.Abs()
					balDate := now
					if !balDate.After(latestDate) {
						balDate = latestDate.Add(time.Second)
					}
					if diff.IsPositive() {
						balType = "buy"
						balDate = earliestDate.Add(-time.Second)
					}
					balCostPrice := h.Price
					if !balCostPrice.IsPositive() {
						balCostPrice = h.CostPrice
					}
					balLot := models.HoldingLot{
						ID:         uuid.New(),
						HoldingID:  h.ID,
						Type:       balType,
						Date:       balDate,
						Shares:     balShares,
						CostPrice:  balCostPrice,
						Cost:       balShares.Mul(balCostPrice),
						ValueAdded: balShares.Mul(h.Price),
						Fee:        decimal.Zero,
						Source:     apiSyncLotSource,
					}
					if err := models.CreateLot(tx, &balLot); err != nil {
						return err
					}
					allLots = append(allLots, balLot)
				}
				changed := models.RecalcSellLotCosts(h.Symbol, allLots, uuid.Nil())
				for i := range changed {
					if err := tx.Model(&models.HoldingLot{}).
						Where("id = ?", changed[i].ID).
						Update("cost", changed[i].Cost).Error; err != nil {
						return err
					}
				}
				models.RecalcFromLotsWithCashDividends(h, allLots, cashDividendsByHoldingID[h.ID])
				if err := tx.Save(h).Error; err != nil {
					return err
				}
				res.Cleared++
			}
		}

		// 6. Idempotently insert synced dividend events AFTER lots and shares are reconciled
		// so SharesAtPayment reflects reconciled lots as of payment date (or fresh current shares).
		divsByKey := make(map[string][]SyncedDividend)
		for _, div := range payload.Dividends {
			extID := strings.TrimSpace(div.ExternalID)
			if extID == "" || !div.GrossAmount.IsPositive() {
				continue
			}
			sym, name, market, assetID, currency := normalizePositionIdentity(
				div.Symbol, div.Symbol, div.Market, models.AssetStocks, div.Currency,
			)
			_, key, created, err := ensureHolding(sym, name, market, assetID, currency, decimal.Zero, div.PaymentDate, false)
			if err != nil {
				return err
			}
			if created {
				createdKeys[key] = true
			}
			div.ExternalID = extID
			div.Symbol = sym
			div.Market = market
			div.Currency = currency
			divsByKey[key] = append(divsByKey[key], div)
		}

		for key, divs := range divsByKey {
			h := byKey[key]
			lots, err := models.LoadLots(tx, h.ID)
			if err != nil {
				return err
			}
			var existingDivs []models.Dividend
			if err := tx.Where("holding_id = ?", h.ID).Find(&existingDivs).Error; err != nil {
				return err
			}
			existingExt := make(map[string]bool, len(existingDivs))
			totalDividends := decimal.Zero
			cashDividends := decimal.Zero
			for _, d := range existingDivs {
				if d.ExternalID != "" {
					existingExt[d.ExternalID] = true
				}
				totalDividends = totalDividends.Add(d.NetAmount)
				if d.Type == "cash" {
					cashDividends = cashDividends.Add(d.NetAmount)
				}
			}

			addedForHolding := false
			for _, div := range divs {
				if existingExt[div.ExternalID] {
					continue
				}
				tax := div.TaxAmount
				if tax.IsNegative() {
					tax = decimal.Zero
				}
				net := div.GrossAmount.Sub(tax)
				if !net.IsPositive() {
					continue
				}
				divType := strings.ToLower(strings.TrimSpace(div.Type))
				if divType != "cash" && divType != "reinvest" {
					divType = "cash"
				}
				payDate := div.PaymentDate
				if payDate.IsZero() {
					payDate = now
				}
				note := strings.TrimSpace(div.Note)
				if runes := []rune(note); len(runes) > 500 {
					note = string(runes[:500])
				}
				reinvestedShares := decimal.Zero
				if divType == "reinvest" && div.ReinvestedShares.IsPositive() {
					reinvestedShares = div.ReinvestedShares
				}
				row := models.Dividend{
					ID:                uuid.New(),
					UserID:            cfg.UserID,
					PortfolioID:       h.PortfolioID,
					HoldingID:         h.ID,
					Type:              divType,
					GrossAmount:       div.GrossAmount,
					TaxAmount:         tax,
					NetAmount:         net,
					Currency:          div.Currency,
					PaymentDate:       payDate,
					SharesAtPayment:   computeSharesAtDate(lots, payDate, h.Shares),
					ReinvestmentPrice: div.ReinvestmentPrice,
					ReinvestedShares:  reinvestedShares,
					Note:              note,
					ExternalID:        div.ExternalID,
					FundTxID:          uuid.Nil(),
				}
				if err := tx.Create(&row).Error; err != nil {
					return fmt.Errorf("create synced dividend %s: %w", div.ExternalID, err)
				}
				existingExt[div.ExternalID] = true
				totalDividends = totalDividends.Add(net)
				if divType == "cash" {
					cashDividends = cashDividends.Add(net)
				}
				res.DividendsAdded++
				addedForHolding = true
			}

			cashDividendsByHoldingID[h.ID] = cashDividends
			if addedForHolding || !h.TotalDividends.Equal(totalDividends) {
				h.TotalDividends = totalDividends
				models.RecalcFromLotsWithCashDividends(h, lots, cashDividends)
				if err := tx.Save(h).Error; err != nil {
					return err
				}
				if !processedKeys[key] {
					if createdKeys[key] {
						res.Created++
					} else {
						res.Updated++
					}
					processedKeys[key] = true
				}
			}
		}

		return nil
	}()
	if err != nil {
		return nil, err
	}
	return res, nil
}
