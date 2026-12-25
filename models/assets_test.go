package models

import (
	"testing"

	"github.com/shopspring/decimal"
)

func TestIsValidAssetID(t *testing.T) {
	for _, id := range []string{AssetStocks, AssetBonds, AssetCash, AssetCommodities, AssetCrypto, AssetRealEstate, AssetOther} {
		if !IsValidAssetID(id) {
			t.Errorf("expected IsValidAssetID(%q) = true", id)
		}
	}
	for _, id := range []string{"", "stock", "STOCKS", "bond", "funds", "reit"} {
		if IsValidAssetID(id) {
			t.Errorf("expected IsValidAssetID(%q) = false", id)
		}
	}
}

func TestNewZeroAssetMapAndColumn(t *testing.T) {
	m1 := NewZeroAssetMap()
	m2 := NewZeroAssetMap()
	if len(m1) != len(AssetOrder) {
		t.Fatalf("expected %d keys, got %d", len(AssetOrder), len(m1))
	}
	for _, id := range AssetOrder {
		v, ok := m1[id]
		if !ok {
			t.Errorf("missing key %q", id)
		}
		if !v.IsZero() {
			t.Errorf("expected key %q to be zero, got %s", id, v)
		}
	}
	m1[AssetStocks] = decimal.NewFromInt(42)
	if !m2[AssetStocks].IsZero() {
		t.Errorf("expected independent map from NewZeroAssetMap, got %s", m2[AssetStocks])
	}

	c1 := NewZeroAssetMapColumn()
	c2 := NewZeroAssetMapColumn()
	if len(c1) != len(AssetOrder) {
		t.Fatalf("expected %d keys in column, got %d", len(AssetOrder), len(c1))
	}
	for _, id := range AssetOrder {
		if !c1[id].IsZero() {
			t.Errorf("expected column key %q to be zero, got %s", id, c1[id])
		}
	}
	c1[AssetCash] = decimal.NewFromInt(100)
	if !c2[AssetCash].IsZero() {
		t.Errorf("expected independent map from NewZeroAssetMapColumn, got %s", c2[AssetCash])
	}
}

func TestAssetLabel(t *testing.T) {
	for _, id := range AssetOrder {
		want, ok := AssetLabels[id]
		if !ok {
			t.Fatalf("missing AssetLabels entry for %q", id)
		}
		if got := AssetLabel(id); got != want {
			t.Errorf("AssetLabel(%q) = %q, want %q", id, got, want)
		}
	}
	if got := AssetLabel("unknown"); got != "unknown" {
		t.Errorf("AssetLabel(%q) = %q, want %q", "unknown", got, "unknown")
	}
}

func TestAssetMapsMatchAssetOrder(t *testing.T) {
	if len(AssetLabels) != len(AssetOrder) {
		t.Errorf("AssetLabels length %d != AssetOrder length %d", len(AssetLabels), len(AssetOrder))
	}
	if len(AssetShortNames) != len(AssetOrder) {
		t.Errorf("AssetShortNames length %d != AssetOrder length %d", len(AssetShortNames), len(AssetOrder))
	}
	if len(AssetTargetKeys) != len(AssetOrder) {
		t.Errorf("AssetTargetKeys length %d != AssetOrder length %d", len(AssetTargetKeys), len(AssetOrder))
	}
	if len(DefaultAssetTargetPcts) != len(AssetOrder) {
		t.Errorf("DefaultAssetTargetPcts length %d != AssetOrder length %d", len(DefaultAssetTargetPcts), len(AssetOrder))
	}

	sum := decimal.Zero
	for _, id := range AssetOrder {
		if _, ok := AssetLabels[id]; !ok {
			t.Errorf("AssetLabels missing key %q", id)
		}
		if _, ok := AssetShortNames[id]; !ok {
			t.Errorf("AssetShortNames missing key %q", id)
		}
		if key := AssetTargetKey(id); key == "" {
			t.Errorf("AssetTargetKeys missing key %q", id)
		}
		pct := DefaultAssetTargetPct(id)
		if IsCoreDefaultAsset(id) && !pct.Equal(decimal.NewFromInt(25)) {
			t.Errorf("expected core default pct 25 for %q, got %s", id, pct)
		}
		if !IsCoreDefaultAsset(id) && !pct.IsZero() {
			t.Errorf("expected non-core default pct 0 for %q, got %s", id, pct)
		}
		sum = sum.Add(pct)
	}
	if !sum.Equal(decimal.NewFromInt(100)) {
		t.Errorf("expected default target pcts to sum to 100, got %s", sum)
	}
}
