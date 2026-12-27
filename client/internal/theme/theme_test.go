package theme

import "testing"

func TestFontsAndSVGIconsParse(t *testing.T) {
	RegisterFonts()
	if LogoSVG() == nil {
		t.Fatal("expected LogoSVG to parse")
	}
	icons := []struct {
		name string
		fn   func() any
	}{
		{"refresh", func() any { return IconRefresh() }},
		{"eye", func() any { return IconEye() }},
		{"eye-off", func() any { return IconEyeOff() }},
		{"pie", func() any { return IconPieChart() }},
		{"layout", func() any { return IconLayoutGrid() }},
		{"settings", func() any { return IconSettings() }},
		{"users", func() any { return IconUsers() }},
		{"logout", func() any { return IconLogOut() }},
	}
	for _, ic := range icons {
		if ic.fn() == nil {
			t.Fatalf("expected icon %s to parse", ic.name)
		}
	}
	for _, assetID := range []string{"stocks", "bonds", "cash", "commodities", "crypto", "real_estate", "other"} {
		if IconAsset(assetID) == nil {
			t.Fatalf("expected asset icon %s to parse", assetID)
		}
	}
}
