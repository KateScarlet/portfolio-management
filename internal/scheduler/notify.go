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
	prevPrices      map[string]map[PriceKey]decimal.Decimal
	lastDriftAlert  map[string]time.Time
	lastSummaryTime map[string]time.Time
	channels        []notifications.Channel
}

func NewNotifier(db *gorm.DB, router *marketsource.Router) *Notifier {
	n := &Notifier{
		db:              db,
		router:          router,
		prevPrices:      make(map[string]map[PriceKey]decimal.Decimal),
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

	for _, ch := range n.channels {
		if cc, ok := ch.(notifications.CleanupChannel); ok {
			cc.CleanupPortfolio(userID, portfolioID)
		}
	}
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

	for _, ch := range n.channels {
		if cc, ok := ch.(notifications.CleanupChannel); ok {
			cc.CleanupUser(userID)
		}
	}
}

func (n *Notifier) loadPortfolioName(portfolioID uuid.UUID) string {
	var portfolio models.Portfolio
	if err := n.db.Where("id = ?", portfolioID).First(&portfolio).Error; err != nil {
		slog.Error("failed to load portfolio name", "portfolioId", portfolioID, "error", err)
		return ""
	}
	return portfolio.Name
}

func (n *Notifier) NotifyAfterSync(userID, portfolioID uuid.UUID, holdings []models.Holding, syncedPrices map[PriceKey]decimal.Decimal) {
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
	n.checkPriceAlert(userID, portfolioID, portfolioName, activeChannels, holdings, syncedPrices)
	n.checkDriftAlert(userID, portfolioID, portfolioName, activeChannels)
	n.checkSummary(userID, portfolioID, portfolioName, activeChannels, holdings)
}

func (n *Notifier) checkPriceAlert(userID, portfolioID uuid.UUID, portfolioName string, channels []notifications.Channel, holdings []models.Holding, syncedPrices map[PriceKey]decimal.Decimal) {
	settings := notifications.LoadPortfolioSettings(n.db, portfolioID)

	type priceDelta struct {
		changePct decimal.Decimal
		alert     notifications.PriceAlert
	}

	key := notifications.StateKey(userID, portfolioID)
	n.mu.Lock()
	if n.prevPrices[key] == nil {
		n.prevPrices[key] = make(map[PriceKey]decimal.Decimal)
	}
	oldPrices := n.prevPrices[key]

	var deltas []priceDelta
	for pk, newPrice := range syncedPrices {
		oldPrice, ok := oldPrices[pk]
		if !ok || oldPrice.IsZero() {
			continue
		}

		changePct := newPrice.Sub(oldPrice).Div(oldPrice).Mul(decimal.NewFromInt(100))
		for i := range holdings {
			h := &holdings[i]
			if h.Symbol == pk.Symbol && h.Market == pk.Market {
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

	driftThreshold := notifications.ParseThreshold(settings, "driftThreshold")

	snap, err := notifications.BuildDriftSnapshot(n.db, n.router, userID, portfolioID, settings, true)
	if err != nil {
		slog.Error("failed to build drift snapshot, aborting", "userId", userID, "portfolioId", portfolioID, "error", err)
		return
	}
	if snap.Total.IsZero() {
		return
	}

	var alerts []notifications.DriftAlert
	for _, item := range snap.Items {
		if item.Diff.GreaterThan(driftThreshold) || item.Diff.LessThan(driftThreshold.Neg()) {
			alerts = append(alerts, item.Alert)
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
	data, err := notifications.BuildSummaryData(n.db, n.router, userID, portfolioID, settings, holdings, now, true, true)
	if err != nil {
		slog.Error("failed to build summary data, aborting", "userId", userID, "portfolioId", portfolioID, "error", err)
		return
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
