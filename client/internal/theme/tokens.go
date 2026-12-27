package theme

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Colors matching web/src/index.css and web/src/components/ui/styles.ts.
var (
	ColorCanvas       = s.Hex("#F4F5F7")
	ColorSurface      = s.Hex("#FFFFFF")
	ColorSurfaceMuted = s.Hex("#FAFBFD")
	ColorSurfaceHover = s.Hex("#F8F9FB")
	ColorPillBg       = s.Hex("#F1F3F6")
	ColorSegmentBg    = s.Hex("#EFF1F5")

	ColorBorder      = s.Hex("#E6E9EF")
	ColorBorderLight = s.Hex("#EEF0F4")
	ColorInputBorder = s.Hex("#DCE0E8")
	ColorInputHover  = s.Hex("#BFC6D2")

	ColorTextPrimary   = s.Hex("#14161A")
	ColorTextSecondary = s.Hex("#4B5262")
	ColorTextMuted     = s.Hex("#5A6272")
	ColorTextSubtle    = s.Hex("#767E8F")
	ColorTextHint      = s.Hex("#9AA2B1")

	ColorPrimaryBg    = s.Hex("#14161A")
	ColorPrimaryHover = s.Hex("#2B303B")
	ColorWhite        = s.Hex("#FFFFFF")

	ColorEmeraldBg   = s.Hex("#ECFDF5")
	ColorEmeraldText = s.Hex("#047857")
	ColorEmeraldFill = s.Hex("#059669")

	ColorRedBg   = s.Hex("#FEF2F2")
	ColorRedText = s.Hex("#B91C1C")
	ColorRedFill = s.Hex("#DC2626")

	ColorIndigoBg     = s.Hex("#EEF2FF")
	ColorIndigoBorder = s.Hex("#C7D2FE")
	ColorIndigoText   = s.Hex("#4338CA")
)

var (
	CardShadows = []s.BoxShadow{
		{Y: 1, Blur: 2, Color: s.RGBA(15, 23, 42, 0.03)},
		{Y: 4, Blur: 16, Spread: -4, Color: s.RGBA(15, 23, 42, 0.04)},
	}

	CardStyle = s.Of(
		s.Background(ColorSurface),
		s.Radius(16),
		s.BorderWidth(1),
		s.BorderColor(ColorBorder),
		s.Shadow(CardShadows),
	)

	PageCenterStyle = s.Of(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Background(ColorCanvas),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Padding(16),
	)

	LabelStyle = s.Of(
		s.FontSize(12),
		s.FontWeight(s.Medium),
		s.TextColor(ColorTextSecondary),
	)

	InputStyle = s.Of(
		s.Width(s.Fill),
		s.Height(40),
		s.Radius(12),
		s.BorderWidth(1),
		s.BorderColor(ColorInputBorder),
		s.Background(ColorSurface),
		s.Padding(0, 12),
		s.FontSize(14),
		s.TextColor(ColorTextPrimary),
		s.Hover(s.BorderColor(ColorInputHover)),
		s.Focused(s.BorderColor(ColorTextPrimary)),
	)

	BtnPrimaryStyle = s.Of(
		s.Height(40),
		s.Radius(12),
		s.Background(ColorPrimaryBg),
		s.TextColor(ColorWhite),
		s.FontSize(14),
		s.FontWeight(s.Medium),
		s.Padding(0, 16),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Hover(s.Background(ColorPrimaryHover)),
		s.Disabled(s.Opacity(0.45)),
	)

	BtnSecondaryStyle = s.Of(
		s.Height(40),
		s.Radius(12),
		s.BorderWidth(1),
		s.BorderColor(ColorInputBorder),
		s.Background(ColorSurface),
		s.TextColor(ColorTextSecondary),
		s.FontSize(14),
		s.FontWeight(s.Medium),
		s.Padding(0, 14),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Hover(s.Background(ColorSurfaceHover), s.BorderColor(ColorInputHover), s.TextColor(ColorTextPrimary)),
		s.Disabled(s.Opacity(0.45)),
	)

	BtnGhostStyle = s.Of(
		s.Height(36),
		s.Radius(10),
		s.Background(s.Transparent),
		s.TextColor(ColorTextMuted),
		s.FontSize(13),
		s.FontWeight(s.Medium),
		s.Padding(0, 12),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Hover(s.Background(ColorPillBg), s.TextColor(ColorTextPrimary)),
		s.Disabled(s.Opacity(0.45)),
	)

	ErrorBannerStyle = s.Of(
		s.Width(s.Fill),
		s.Radius(12),
		s.Background(ColorRedBg),
		s.Padding(10, 12),
		s.TextColor(ColorRedText),
		s.FontSize(12),
	)
)

const logoSVGSource = `<svg width="96" height="96" viewBox="0 0 96 96" fill="none" xmlns="http://www.w3.org/2000/svg">
  <circle cx="48" cy="48" r="31" stroke="#F1F3F5" stroke-width="12" />
  <g transform="rotate(-90 48 48)">
    <circle cx="48" cy="48" r="31" stroke="#1A1A1A" stroke-width="12" stroke-linecap="round" stroke-dasharray="39 155.78" stroke-dashoffset="0" />
    <circle cx="48" cy="48" r="31" stroke="#868E96" stroke-width="12" stroke-linecap="round" stroke-dasharray="39 155.78" stroke-dashoffset="-48" />
    <circle cx="48" cy="48" r="31" stroke="#DDE2E6" stroke-width="12" stroke-linecap="round" stroke-dasharray="39 155.78" stroke-dashoffset="-96" />
    <circle cx="48" cy="48" r="31" stroke="#D4AF37" stroke-width="12" stroke-linecap="round" stroke-dasharray="39 155.78" stroke-dashoffset="-144" />
  </g>
  <circle cx="48" cy="48" r="18" fill="white" />
</svg>`

var parsedLogo *ui.SVG

// LogoSVG returns the parsed brand SVG logo (cached).
func LogoSVG() *ui.SVG {
	if parsedLogo == nil {
		svg, err := ui.ParseSVG([]byte(logoSVGSource))
		if err == nil {
			parsedLogo = svg
		}
	}
	return parsedLogo
}
