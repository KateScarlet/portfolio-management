package views

import (
	"portfolio-management/client/internal/api"
	"portfolio-management/client/internal/domain"
	"portfolio-management/client/internal/state"
	"portfolio-management/client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"
)

// MountSummaryModal attaches the cross-portfolio SummaryDashboard dialog.
func MountSummaryModal(app *state.AppState) {
	ui.Dialog(app.Phase3.ShowSummaryModal, func(panel ui.Element) {
		panel.Style(theme.CardStyle, s.Width(640), s.Padding(24), s.Gap(16))

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Text("投资组合汇总").Style(s.FontSize(17), s.FontWeight(s.Semibold), s.TextColor(theme.ColorTextPrimary))
			ui.Button("关闭").Style(theme.BtnGhostStyle, s.Height(30)).OnClick(func() {
				app.Phase3.ShowSummaryModal.Set(false)
			})
		})

		ui.Dynamic(func() {
			if app.Phase3.SummaryLoading.Get() {
				ui.Row().Style(s.Width(s.Fill), s.Padding(32), s.Align(s.Center), s.Justify(s.Center), s.Gap(10)).Children(func() {
					ui.Spinner()
					ui.Text("正在汇总所有投资组合...").Style(s.FontSize(13), s.TextColor(theme.ColorTextSubtle))
				})
				return
			}

			sum := app.Phase3.Summary.Get()
			if sum == nil {
				ui.Text("暂无汇总数据").Style(s.FontSize(13), s.TextColor(theme.ColorTextSubtle))
				return
			}

			cur := app.Settings.Get().DisplayCurrency
			totalD := domain.ParseDecimal(sum.Total)
			principalD := domain.ParseDecimal(sum.Principal)
			pnlD := totalD.Sub(principalD)

			// Hero totals + Donut
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(20), s.Wrap(true)).Children(func() {
				donut := ui.Box().Style(s.Width(120), s.Height(120))
				donut.Draw(func(p *ui.Painter, r ui.Rect) {
					var vals []float64
					var cols []s.Color
					for _, id := range api.AssetOrder {
						v := domain.ParseDecimal(sum.Assets[id]).InexactFloat64()
						if v > 0 {
							vals = append(vals, v)
							cols = append(cols, s.Hex(api.AssetDefinitions[id].ColorHex))
						}
					}
					cx, cy := r.X+r.W/2, r.Y+r.H/2
					outer := min(r.W, r.H)/2 - 3
					inner := outer * 0.62
					if len(vals) == 0 {
						full := chart.Pie([]float64{1}, 0)
						p.FillPath(chart.Sector(cx, cy, inner, outer, full[0]), theme.ColorSegmentBg)
						return
					}
					for i, sl := range chart.Pie(vals, 0.03) {
						p.FillPath(chart.Sector(cx, cy, inner, outer, sl), cols[i])
					}
				})

				ui.Column().Style(s.Grow(1), s.Gap(6)).Children(func() {
					ui.Text("全部组合总资产").Style(s.FontSize(12), s.TextColor(theme.ColorTextSubtle))
					ui.Text(domain.FormatCurrencyDecimal(totalD, cur)).Style(
						s.FontSize(26),
						s.FontWeight(s.Bold),
						s.TextColor(theme.ColorTextPrimary),
						privacyBlurAttr(app),
					)
					ui.Row().Style(s.Gap(16)).Children(func() {
						ui.Text("总本金 "+domain.FormatCurrencyDecimal(principalD, cur)).Style(s.FontSize(12), s.TextColor(theme.ColorTextSecondary), privacyBlurAttr(app))
						ui.Text("总盈亏 "+domain.FormatSignedCurrency(pnlD, cur)).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(profitColor(app, pnlD)), privacyBlurAttr(app))
					})
				})
			})

			// Cross-Portfolio Summary Analytics Chart & Metrics
			if sa := app.Phase3.SummaryAnalytics.Get(); sa != nil {
				ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
					ui.Text("跨组合绩效走势").Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(theme.ColorTextPrimary))
					if len(sa.Series) >= 2 {
						vals := make([]float64, len(sa.Series))
						for i, pt := range sa.Series {
							vals[i] = pt.NAV
						}
						lo, hi := chart.Extent(vals...)
						if hi-lo < 1e-6 {
							lo -= 0.1
							hi += 0.1
						}
						yScale := chart.NewLinear(lo, hi).Nice(3)
						xs := make([]float32, len(vals))
						ys := make([]float32, len(vals))
						baseYs := make([]float32, len(vals))
						for i, v := range vals {
							xs[i] = float32(i) / float32(len(vals)-1)
							ys[i] = yScale.At(v)
						}
						chart.Plot(chart.Axes{Left: yScale.Ticks(3), Gap: 6}, func(area ui.Element) {
							area.Draw(func(p *ui.Painter, r ui.Rect) {
								p.FillPath(chart.Area(r, xs, baseYs, ys, chart.CurveLinear), s.RGBA(20, 22, 26, 0.08))
								p.StrokePath(chart.Line(r, xs, ys, chart.CurveLinear), 2, theme.ColorPrimaryBg)
							})
						}).Style(s.Width(s.Fill), s.Height(140))
					}
					ui.Box().Style(s.Width(s.Fill), s.Columns(s.Repeat(4, s.Fr(1))), s.Gap(8)).Children(func() {
						metricTile("TWR", formatOptPct(sa.Metrics.TWR))
						metricTile("XIRR", formatOptPct(sa.Metrics.XIRR))
						metricTile("最大回撤", formatOptPct(sa.Metrics.MaxDrawdown))
						metricTile("夏普比率", formatOptNum(sa.Metrics.SharpeRatio))
					})
				})
			}

			// Cross-Portfolio Tag Summary Breakdown
			if len(sum.Tags) > 0 {
				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					ui.Text("跨组合标签分布").Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(theme.ColorTextPrimary))
					for _, tg := range sum.Tags {
						t := tg
						col := t.Color
						if col == "" {
							col = "#4F46E5"
						}
						ui.Row().Style(
							s.Width(s.Fill),
							s.Radius(10),
							s.BorderWidth(1),
							s.BorderColor(theme.ColorBorderLight),
							s.Padding(8, 12),
							s.Align(s.Center),
							s.Justify(s.SpaceBetween),
						).Children(func() {
							ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
								ui.Box().Style(s.Width(9), s.Height(9), s.Radius(5), s.Background(s.Hex(col)))
								ui.Text(t.Name).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(theme.ColorTextPrimary))
							})
							ui.Row().Style(s.Gap(12)).Children(func() {
								ui.Text(domain.FormatCurrency(t.Value, cur)).Style(s.FontSize(12), s.TextColor(theme.ColorTextSecondary), theme.FontMono, privacyBlurAttr(app))
								ui.Text(domain.FormatPercent(t.Pct, 1)).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(theme.ColorTextPrimary), theme.FontMono)
							})
						})
					}
				})
			}

			// Per-portfolio breakdown
			ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				ui.Text("各组合明细").Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(theme.ColorTextPrimary))
				for _, item := range sum.Portfolios {
					pf := item
					pTotal := domain.ParseDecimal(pf.Total)
					pPrin := domain.ParseDecimal(pf.Principal)
					pPnl := pTotal.Sub(pPrin)
					ui.Row().Style(
						s.Width(s.Fill),
						s.Radius(10),
						s.BorderWidth(1),
						s.BorderColor(theme.ColorBorderLight),
						s.Padding(10, 14),
						s.Align(s.Center),
						s.Justify(s.SpaceBetween),
					).Children(func() {
						ui.Text(pf.Name).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(theme.ColorTextPrimary))
						ui.Row().Style(s.Gap(14)).Children(func() {
							ui.Text(domain.FormatCurrencyDecimal(pTotal, cur)).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(theme.ColorTextPrimary), theme.FontMono, privacyBlurAttr(app))
							ui.Text(domain.FormatSignedCurrency(pPnl, cur)).Style(s.FontSize(12), s.TextColor(profitColor(app, pPnl)), theme.FontMono, privacyBlurAttr(app))
						})
					})
				}
			})
		})
	})
}
