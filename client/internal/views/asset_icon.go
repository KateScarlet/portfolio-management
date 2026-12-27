package views

import (
	"portfolio-management/client/internal/api"
	"portfolio-management/client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// assetIconBox renders the colored rounded-square Lucide icon block matching web AssetIcon.tsx.
func assetIconBox(assetID api.AssetID, boxSize float32) {
	info := api.AssetDefinitions[assetID]
	bg := s.Hex(info.ColorHex)
	iconColor := theme.ColorWhite
	attrs := []s.Attr{
		s.Width(boxSize),
		s.Height(boxSize),
		s.Radius(8),
		s.Background(bg),
		s.Align(s.Center),
		s.Justify(s.Center),
	}
	if assetID == api.AssetCash {
		attrs = append(attrs, s.BorderWidth(1), s.BorderColor(s.Hex("#D5DAE3")))
		iconColor = s.Hex("#4B5262")
	}
	ui.Row().Style(attrs...).Children(func() {
		if svg := theme.IconAsset(string(assetID)); svg != nil {
			ui.Icon(svg).Style(s.Width(boxSize*0.52), s.Height(boxSize*0.52), s.TextColor(iconColor))
		}
	})
}
