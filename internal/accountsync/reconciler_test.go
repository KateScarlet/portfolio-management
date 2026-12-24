package accountsync

import (
	"testing"
	"time"

	"portfolio-management/models"

	"github.com/shopspring/decimal"
)

func TestNormalizePositionIdentity(t *testing.T) {
	sym, name, market, assetID, currency := normalizePositionIdentity("aapl", "", "us", "", "")
	if sym != "AAPL.US" || name != "AAPL.US" || market != "US" || assetID != "stocks" || currency != "USD" {
		t.Fatalf("unexpected normalized identity: sym=%q name=%q market=%q assetId=%q currency=%q",
			sym, name, market, assetID, currency)
	}

	if got := holdingKey("aapl.us", "Apple", "stocks"); got != "S|AAPL.US" {
		t.Fatalf("unexpected holdingKey: %q", got)
	}
	if got := holdingKey("", "Cash Wallet", "cash"); got != "M|Cash Wallet|cash" {
		t.Fatalf("unexpected manual holdingKey: %q", got)
	}
}

func TestComputeSharesAtDate(t *testing.T) {
	t1 := time.Date(2026, 1, 10, 0, 0, 0, 0, time.UTC)
	pay := time.Date(2026, 2, 15, 0, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)

	// Historical lots: bought 100 before payDate, sold 100 after payDate (current shares = 0).
	lots := []models.HoldingLot{
		{Type: "buy", Date: t1, Shares: decimal.NewFromInt(100)},
		{Type: "sell", Date: t2, Shares: decimal.NewFromInt(100)},
	}
	if got := computeSharesAtDate(lots, pay, decimal.Zero); !got.Equal(decimal.NewFromInt(100)) {
		t.Fatalf("expected 100 shares at payment date, got %s", got)
	}

	// Snapshot-only lot dated after payDate: should fall back to reconciled current shares.
	snapLots := []models.HoldingLot{
		{Type: "buy", Date: t2, Shares: decimal.NewFromInt(50)},
	}
	if got := computeSharesAtDate(snapLots, pay, decimal.NewFromInt(50)); !got.Equal(decimal.NewFromInt(50)) {
		t.Fatalf("expected fallback 50 shares for snapshot lot, got %s", got)
	}
}
