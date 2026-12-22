package scheduler

import (
	"log/slog"
	"maps"
	"strings"
	"sync"
	"time"
	"uuid"

	"portfolio-management/internal/marketsource"
	"portfolio-management/internal/notifications"
	"portfolio-management/internal/notifications/bark"
	"portfolio-management/internal/notifications/telegram"
	"portfolio-management/models"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type Notifier struct {
	db              *gorm.DB
	router          *marketsource.Router
	mu              sync.RWMutex
	prevPrices      map[string]map[string]decimal.Decimal
	lastDriftAlert  map[string]time.Time
	lastSummaryTime map[string]time.Time
	channels        []notifications.Channel
}

func NewNotifier(db *gorm.DB, router *marketsource.Router) *Notifier {
	n := &Notifier{
		db:              db,
		router:          router,
		prevPrices:      make(map[string]map[string]decimal.Decimal),
		lastDriftAlert:  make(map[string]time.Time),
		lastSummaryTime: make(map[string]time.Time),
	}
	n.channels = []notifications.Channel{
		telegram.NewChannel(db),
		bark.NewChannel(db),
	}
	return n
}

func (n *Notifier) CleanupPortfolio(userID, portfolioID uuid.UUID) {
	key := notifications.StateKey(userID, portfolioID)
	prefix := key + ":"
	n.mu.Lock()
	delete(n.prevPrices, key)
	for k := range n.lastDriftAlert {
		if k == key || strings.HasPrefix(k, prefix) {
			delete(n.lastDriftAlert, k)
		}
	}
	for k := range n.lastSummaryTime {
		if k == key || strings.HasPrefix(k, prefix) {
			delete(n.lastSummaryTime, k)
		}
	}
	n.mu.Unlock()
}

func (n *Notifier) CleanupUser(userID uuid.UUID) {
	prefix := userID.String() + ":"
	n.mu.Lock()
	for k := range n.prevPrices {
		if strings.HasPrefix(k, prefix) {
			delete(n.prevPrices, k)
		}
	}
	for k := range n.lastDriftAlert {
		if strings.HasPrefix(k, prefix) {
			delete(n.lastDriftAlert, k)
		}
	}
	for k := range n.lastSummaryTime {
		if strings.HasPrefix(k, prefix) {
			delete(n.lastSummaryTime, k)
		}
	}
	n.mu.Unlock()
}

func (n *Notifier) loadPortfolioName(portfolioID uuid.UUID) string {
	var portfolio models.Portfolio
	if err := n.db.Where("id = ?", portfolioID).First(&portfolio).Error; err != nil {
		slog.Error("failed to load portfolio name", "portfolioId", portfolioID, "error", err)
		return ""
	}
	return portfolio.Name
}

func (n *Notifier) NotifyAfterSync(userID, portfolioID uuid.UUID, holdings []models.Holding, syncedSymbols map[string]decimal.Decimal) {
	var activeChannels []notifications.Channel
	for _, ch := range n.channels {
		if ch.IsEnabled(userID, portfolioID, n.db) {
			activeChannels = append(activeChannels, ch)
		}
	}
	if len(activeChannels) == 0 {
		return
	}

	portfolioName := n.loadPortfolioName(portfolioID)
	n.checkPriceAlert(userID, portfolioID, portfolioName, activeChannels, holdings, syncedSymbols)
	n.checkDriftAlert(userID, portfolioID, portfolioName, activeChannels)
	n.checkSummary(userID, portfolioID, portfolioName, activeChannels, holdings)
}

func (n *Notifier) checkPriceAlert(userID, portfolioID uuid.UUID, portfolioName string, channels []notifications.Channel, holdings []models.Holding, syncedPrices map[string]decimal.Decimal) {
	settings := notifications.LoadPortfolioSettings(n.db, portfolioID)

	type priceDelta struct {
		changePct decimal.Decimal
		alert     notifications.PriceAlert
	}

	key := notifications.StateKey(userID, portfolioID)
	n.mu.Lock()
	if n.prevPrices[key] == nil {
		n.prevPrices[key] = make(map[string]decimal.Decimal)
	}
	oldPrices := n.prevPrices[key]

	var deltas []priceDelta
	for symbol, newPrice := range syncedPrices {
		oldPrice, ok := oldPrices[symbol]
		if !ok || oldPrice.IsZero() {
			continue
		}

		changePct := newPrice.Sub(oldPrice).Div(oldPrice).Mul(decimal.NewFromInt(100))
		for i := range holdings {
			h := &holdings[i]
			if h.Symbol == symbol {
				arrow := "📈"
				if changePct.IsNegative() {
					arrow = "📉"
				}
				deltas = append(deltas, priceDelta{
					changePct: changePct,
					alert: notifications.PriceAlert{
						Arrow:     arrow,
						Name:      h.Name,
						Symbol:    h.Symbol,
						Price:     newPrice.StringFixed(2),
						ChangePct: changePct.StringFixed(1),
					},
				})
				break
			}
		}
	}

	maps.Copy(oldPrices, syncedPrices)
	n.mu.Unlock()

	if len(deltas) == 0 {
		return
	}

	for _, ch := range channels {
		if !ch.IsPriceAlertEnabled(settings) {
			continue
		}
		threshold := ch.PriceThreshold(settings)
		var chAlerts []notifications.PriceAlert
		for _, d := range deltas {
			if d.changePct.GreaterThan(threshold) || d.changePct.LessThan(threshold.Neg()) {
				chAlerts = append(chAlerts, d.alert)
			}
		}
		if len(chAlerts) == 0 {
			continue
		}
		if err := ch.SendPriceAlert(userID, portfolioID, portfolioName, chAlerts, n.db); err != nil {
			slog.Error("failed to send price alert", "channel", ch.Name(), "userId", userID, "portfolioId", portfolioID, "error", err)
		}
	}
}

func (n *Notifier) checkDriftAlert(userID, portfolioID uuid.UUID, portfolioName string, channels []notifications.Channel) {
	settings := notifications.LoadPortfolioSettings(n.db, portfolioID)

	now := time.Now()
	key := notifications.StateKey(userID, portfolioID)

	n.mu.RLock()
	var eligibleChannels []notifications.Channel
	for _, ch := range channels {
		if !ch.IsDriftAlertEnabled(settings) {
			continue
		}
		chKey := key + ":" + ch.Name()
		if lastAlert, exists := n.lastDriftAlert[chKey]; exists && now.Sub(lastAlert) < 24*time.Hour {
			continue
		}
		eligibleChannels = append(eligibleChannels, ch)
	}
	n.mu.RUnlock()

	if len(eligibleChannels) == 0 {
		return
	}

	displayCurrency := settings["displayCurrency"]
	if displayCurrency == "" {
		displayCurrency = "CNY"
	}
	driftThreshold := notifications.ParseThreshold(settings, "driftThreshold")

	var holdings []models.Holding
	if err := n.db.Where("portfolio_id = ?", portfolioID).Find(&holdings).Error; err != nil {
		return
	}

	for i := range holdings {
		h := &holdings[i]
		if h.Currency != "" && h.Currency != displayCurrency && !h.Value.IsZero() {
			pair := h.Currency + displayCurrency
			rate, err := n.router.ExchangeRate(userID, pair)
			if err != nil {
				slog.Error("failed to fetch exchange rate for drift alert, aborting", "pair", pair, "error", err)
				return
			}
			h.Value = h.Value.Mul(rate)
		}
	}

	assets := map[string]decimal.Decimal{
		"stocks":      decimal.Zero,
		"bonds":       decimal.Zero,
		"cash":        decimal.Zero,
		"commodities": decimal.Zero,
	}
	total := decimal.Zero
	for i := range holdings {
		h := &holdings[i]
		assets[h.AssetId] = assets[h.AssetId].Add(h.Value)
		total = total.Add(h.Value)
	}

	var funds []models.AvailableFund
	if err := n.db.Where("user_id = ? AND portfolio_id = ?", userID, portfolioID).Find(&funds).Error; err != nil {
		slog.Error("failed to load available funds for drift alert", "userId", userID, "portfolioId", portfolioID, "error", err)
		return
	}
	for _, f := range funds {
		amt := f.Amount
		if f.Currency != "" && f.Currency != displayCurrency && !amt.IsZero() {
			pair := f.Currency + displayCurrency
			rate, err := n.router.ExchangeRate(userID, pair)
			if err != nil {
				slog.Error("failed to fetch exchange rate for drift alert fund, aborting", "pair", pair, "error", err)
				return
			}
			amt = amt.Mul(rate)
		}
		total = total.Add(amt)
	}

	if total.IsZero() {
		return
	}

	targetPcts := map[string]decimal.Decimal{
		"stocks":      decimal.NewFromInt(25),
		"bonds":       decimal.NewFromInt(25),
		"cash":        decimal.NewFromInt(25),
		"commodities": decimal.NewFromInt(25),
	}
	for id := range targetPcts {
		if v := settings["target"+strings.ToUpper(id[:1])+id[1:]]; v != "" {
			if pct, err := decimal.NewFromString(v); err == nil {
				targetPcts[id] = pct
			}
		}
	}

	targetTotal := decimal.Zero
	for _, v := range targetPcts {
		targetTotal = targetTotal.Add(v)
	}
	if targetTotal.GreaterThan(decimal.Zero) && !targetTotal.Equal(decimal.NewFromInt(100)) {
		for id := range targetPcts {
			targetPcts[id] = targetPcts[id].Div(targetTotal).Mul(decimal.NewFromInt(100))
		}
	}

	assetNames := map[string]string{
		"stocks":      "股票",
		"bonds":       "债券",
		"cash":        "现金",
		"commodities": "商品",
	}

	var alerts []notifications.DriftAlert
	for id, value := range assets {
		pct := value.Div(total).Mul(decimal.NewFromInt(100))
		diff := pct.Sub(targetPcts[id])
		if diff.GreaterThan(driftThreshold) || diff.LessThan(driftThreshold.Neg()) {
			alerts = append(alerts, notifications.DriftAlert{
				AssetName: assetNames[id],
				Pct:       pct.StringFixed(1),
				Target:    targetPcts[id].StringFixed(0),
				Diff:      diff.StringFixed(1),
			})
		}
	}

	if len(alerts) == 0 {
		return
	}

	var sentKeys []string
	for _, ch := range eligibleChannels {
		if err := ch.SendDriftAlert(userID, portfolioID, portfolioName, alerts, n.db); err != nil {
			slog.Error("failed to send drift alert", "channel", ch.Name(), "userId", userID, "portfolioId", portfolioID, "error", err)
		} else {
			sentKeys = append(sentKeys, key+":"+ch.Name())
		}
	}

	if len(sentKeys) > 0 {
		sentAt := time.Now()
		n.mu.Lock()
		for _, chKey := range sentKeys {
			n.lastDriftAlert[chKey] = sentAt
		}
		n.mu.Unlock()
	}
}

func (n *Notifier) checkSummary(userID, portfolioID uuid.UUID, portfolioName string, channels []notifications.Channel, holdings []models.Holding) {
	now := time.Now()
	key := notifications.StateKey(userID, portfolioID)

	var shouldSendChannels []notifications.Channel
	for _, ch := range channels {
		chKey := key + ":" + ch.Name()
		n.mu.RLock()
		lastTime := n.lastSummaryTime[chKey]
		n.mu.RUnlock()
		if ch.ShouldSendSummary(userID, portfolioID, lastTime, now, n.db) {
			shouldSendChannels = append(shouldSendChannels, ch)
		}
	}
	if len(shouldSendChannels) == 0 {
		return
	}

	settings := notifications.LoadPortfolioSettings(n.db, portfolioID)
	displayCurrency := settings["displayCurrency"]
	if displayCurrency == "" {
		displayCurrency = "CNY"
	}

	convertedHoldings := make([]models.Holding, len(holdings))
	copy(convertedHoldings, holdings)
	for i := range convertedHoldings {
		h := &convertedHoldings[i]
		if h.Currency != "" && h.Currency != displayCurrency && (!h.Value.IsZero() || !h.Cost.IsZero()) {
			pair := h.Currency + displayCurrency
			rate, err := n.router.ExchangeRate(userID, pair)
			if err != nil {
				slog.Error("failed to fetch exchange rate for summary, aborting", "pair", pair, "error", err)
				return
			}
			h.Value = h.Value.Mul(rate)
			h.Cost = h.Cost.Mul(rate)
		}
	}

	assets := map[string]decimal.Decimal{
		"stocks":      decimal.Zero,
		"bonds":       decimal.Zero,
		"cash":        decimal.Zero,
		"commodities": decimal.Zero,
	}
	total := decimal.Zero
	for i := range convertedHoldings {
		h := &convertedHoldings[i]
		assets[h.AssetId] = assets[h.AssetId].Add(h.Value)
		total = total.Add(h.Value)
	}

	var funds []models.AvailableFund
	if err := n.db.Where("user_id = ? AND portfolio_id = ?", userID, portfolioID).Find(&funds).Error; err != nil {
		slog.Error("failed to load available funds for summary", "userId", userID, "portfolioId", portfolioID, "error", err)
		return
	}
	for _, f := range funds {
		amt := f.Amount
		if f.Currency != "" && f.Currency != displayCurrency && !amt.IsZero() {
			pair := f.Currency + displayCurrency
			rate, err := n.router.ExchangeRate(userID, pair)
			if err != nil {
				slog.Error("failed to fetch exchange rate for summary fund, aborting", "pair", pair, "error", err)
				return
			}
			amt = amt.Mul(rate)
		}
		total = total.Add(amt)
	}

	var txs []models.FundTransaction
	if err := n.db.Where("portfolio_id = ? AND type IN ?", portfolioID, []string{"transfer_in", "transfer_out"}).Find(&txs).Error; err != nil {
		slog.Error("failed to load fund transactions for summary", "portfolioId", portfolioID, "error", err)
		return
	}
	byCurrency := make(map[string]decimal.Decimal)
	for i := range txs {
		if txs[i].Type == "transfer_in" {
			byCurrency[txs[i].Currency] = byCurrency[txs[i].Currency].Add(txs[i].Amount)
		} else {
			byCurrency[txs[i].Currency] = byCurrency[txs[i].Currency].Sub(txs[i].Amount)
		}
	}
	principal := decimal.Zero
	for currency, amount := range byCurrency {
		if currency == displayCurrency || amount.IsZero() {
			principal = principal.Add(amount)
			continue
		}
		rate, err := n.router.ExchangeRate(userID, currency+displayCurrency)
		if err != nil {
			slog.Error("failed to fetch exchange rate for summary principal, aborting", "pair", currency+displayCurrency, "error", err)
			return
		}
		principal = principal.Add(amount.Mul(rate))
	}

	assetNames := map[string]string{
		"stocks":      "股票",
		"bonds":       "债券",
		"cash":        "现金",
		"commodities": "商品",
	}

	// Group holdings by asset class
	holdingsByAsset := make(map[string][]models.Holding)
	for i := range convertedHoldings {
		h := &convertedHoldings[i]
		holdingsByAsset[h.AssetId] = append(holdingsByAsset[h.AssetId], *h)
	}

	summaryAssets := make([]notifications.SummaryAsset, 0, 4)
	for _, id := range []string{"stocks", "bonds", "cash", "commodities"} {
		pct := decimal.Zero
		if total.IsPositive() {
			pct = assets[id].Div(total).Mul(decimal.NewFromInt(100))
		}

		var summaryHoldings []notifications.SummaryHolding
		for i := range holdingsByAsset[id] {
			h := &holdingsByAsset[id][i]
			hPct := decimal.Zero
			if total.IsPositive() {
				hPct = h.Value.Div(total).Mul(decimal.NewFromInt(100))
			}
			hPnL := ""
			if h.Cost.IsPositive() {
				pnl := h.Value.Sub(h.Cost).Div(h.Cost).Mul(decimal.NewFromInt(100))
				hPnL = pnl.StringFixed(1)
			}
			summaryHoldings = append(summaryHoldings, notifications.SummaryHolding{
				Name:  h.Name,
				Pct:   hPct.StringFixed(1),
				Value: h.Value.StringFixed(2),
				PnL:   hPnL,
			})
		}

		summaryAssets = append(summaryAssets, notifications.SummaryAsset{
			Name:     assetNames[id],
			Pct:      pct.StringFixed(1),
			Value:    assets[id].StringFixed(2),
			Holdings: summaryHoldings,
		})
	}

	data := notifications.SummaryData{
		CurrencySymbol: notifications.CurrencySymbol(displayCurrency),
		Total:          total.StringFixed(2),
		Principal:      principal.StringFixed(2),
		Date:           now.Format("2006-01-02"),
		Assets:         summaryAssets,
	}
	if principal.IsPositive() {
		pnl := total.Sub(principal).Div(principal).Mul(decimal.NewFromInt(100))
		data.PnL = pnl.StringFixed(2)
	}

	var sentKeys []string
	for _, ch := range shouldSendChannels {
		if err := ch.SendSummary(userID, portfolioID, portfolioName, data, n.db); err != nil {
			slog.Error("failed to send summary", "channel", ch.Name(), "userId", userID, "portfolioId", portfolioID, "error", err)
		} else {
			sentKeys = append(sentKeys, key+":"+ch.Name())
		}
	}

	if len(sentKeys) > 0 {
		n.mu.Lock()
		for _, chKey := range sentKeys {
			n.lastSummaryTime[chKey] = now
		}
		n.mu.Unlock()
	}
}
