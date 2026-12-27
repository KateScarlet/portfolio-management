package views

import (
	"fmt"
	"math"

	"portfolio-management/client/internal/domain"
	"portfolio-management/client/internal/state"
	"portfolio-management/client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"
)

var analyticsRanges = []string{"1M", "3M", "6M", "YTD", "1Y", "ALL"}

var benchmarkLabels = []string{"无基准", "沪深 300", "中证 A500", "标普 500", "纳斯达克 100", "恒生指数"}
var benchmarkLabelToID = map[string]string{
	"无基准":     "",
	"沪深 300":  "CSI300",
	"中证 A500": "CSIA500",
	"标普 500":  "SP500",
	"纳斯达克 100": "NDX",
	"恒生指数":    "HSI",
}

// PerformanceCardView renders the 3-mode performance chart (NAV / Value / Drawdown), benchmark comparison, and metrics grid.
func PerformanceCardView(app *state.AppState) {
	uiCtx := ui.Current()
	benchLabel := ui.NewSignal("无基准")
	ui.Watch(benchLabel.Get, func(lbl, _ string) {
		nextID := benchmarkLabelToID[lbl]
		if app.Phase3.AnalyticsBenchmark.Peek() == nextID {
			return
		}
		app.Phase3.AnalyticsBenchmark.Set(nextID)
		if p := app.CurrentPortfolio.Peek(); p != nil {
			app.LoadPortfolioAnalytics(uiCtx, p.ID)
		}
	})

	ui.Column().Style(theme.CardStyle, s.Width(s.Fill)).Children(func() {
		// Header: Title + Chart Mode Switcher + Range Pills + Benchmark Select
		ui.Row().Style(
			s.Width(s.Fill),
			s.Padding(14, 20),
			s.BorderWidth(0, 0, 1, 0),
			s.BorderColor(theme.ColorBorderLight),
			s.Align(s.Center),
			s.Justify(s.SpaceBetween),
			s.Gap(10),
			s.Wrap(true),
		).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(12), s.Wrap(true)).Children(func() {
				ui.Text("收益走势").Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(theme.ColorTextPrimary))

				ui.Row().Style(s.Background(theme.ColorSegmentBg), s.Radius(10), s.Padding(2), s.Gap(2)).Children(func() {
					chartModeBtn("单位净值", "nav", app)
					chartModeBtn("总资产与本金", "value", app)
					chartModeBtn("回撤", "drawdown", app)
				})
			})

			ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
				ui.Row().Style(s.Gap(4)).Children(func() {
					for _, rk := range analyticsRanges {
						key := rk
						ui.Button(key).Style(
							s.Height(26),
							s.Radius(7),
							s.Padding(0, 8),
							s.FontSize(11),
							s.FontWeight(s.Medium),
							s.Background(func() s.Color {
								if app.Phase3.AnalyticsRange.Get() == key {
									return theme.ColorPrimaryBg
								}
								return theme.ColorPillBg
							}),
							s.TextColor(func() s.Color {
								if app.Phase3.AnalyticsRange.Get() == key {
									return theme.ColorWhite
								}
								return theme.ColorTextSecondary
							}),
						).OnClick(func() {
							app.Phase3.AnalyticsRange.Set(key)
							if p := app.CurrentPortfolio.Get(); p != nil {
								app.LoadPortfolioAnalytics(uiCtx, p.ID)
							}
						})
					}
				})

				ui.Select(benchLabel, benchmarkLabels).Style(s.Width(124), s.Height(28))
			})
		})

		// Body
		ui.Column().Style(s.Width(s.Fill), s.Padding(20), s.Gap(16)).Children(func() {
			// GPU Line/Area Chart Canvas
			ui.Dynamic(func() {
				analytics := app.Phase3.Analytics.Get()
				mode := app.Phase3.ChartMode.Get()
				if analytics == nil || len(analytics.Series) < 2 {
					ui.Column().Style(
						s.Width(s.Fill),
						s.Height(180),
						s.Radius(12),
						s.Background(theme.ColorSurfaceMuted),
						s.Align(s.Center),
						s.Justify(s.Center),
						s.Gap(6),
					).Children(func() {
						ui.Text("暂无足够快照数据绘制收益曲线").Style(s.FontSize(13), s.TextColor(theme.ColorTextSubtle))
						ui.Text("记录至少 2 条历史快照后即可查看净值与回撤走势").Style(s.FontSize(11), s.TextColor(theme.ColorTextHint))
					})
					return
				}

				series := analytics.Series
				n := len(series)
				primaryVals := make([]float64, n)
				secondaryVals := make([]float64, 0, n)
				hasSecondary := false

				for i, pt := range series {
					switch mode {
					case "value":
						primaryVals[i] = domain.ParseDecimal(pt.Total).InexactFloat64()
						secondaryVals = append(secondaryVals, domain.ParseDecimal(pt.Principal).InexactFloat64())
						hasSecondary = true
					case "drawdown":
						primaryVals[i] = pt.Drawdown * 100
						if pt.BenchmarkDrawdown != nil {
							secondaryVals = append(secondaryVals, *pt.BenchmarkDrawdown*100)
							hasSecondary = true
						}
					default: // nav
						primaryVals[i] = pt.NAV
						if pt.BenchmarkNAV != nil {
							secondaryVals = append(secondaryVals, *pt.BenchmarkNAV)
							hasSecondary = true
						}
					}
				}

				allVals := append([]float64(nil), primaryVals...)
				if hasSecondary {
					allVals = append(allVals, secondaryVals...)
				}
				lo, hi := chart.Extent(allVals...)
				if math.Abs(hi-lo) < 1e-6 {
					lo -= 1
					hi += 1
				}
				yScale := chart.NewLinear(lo, hi).Nice(4)

				xs := make([]float32, n)
				ys := make([]float32, n)
				baseYs := make([]float32, n)
				for i := 0; i < n; i++ {
					xs[i] = float32(i) / float32(n-1)
					ys[i] = yScale.At(primaryVals[i])
					baseYs[i] = 0
				}

				var secYs []float32
				if hasSecondary && len(secondaryVals) == n {
					secYs = make([]float32, n)
					for i := 0; i < n; i++ {
						secYs[i] = yScale.At(secondaryVals[i])
					}
				}

				lineColor := theme.ColorPrimaryBg
				fillColor := s.RGBA(20, 22, 26, 0.08)
				if mode == "drawdown" {
					lineColor = theme.ColorRedFill
					fillColor = s.RGBA(220, 38, 38, 0.12)
				}

				selIdx := ui.NewSignal(-1)

				// Interactive Hover Detail Tooltip Bar
				ui.Dynamic(func() {
					idx := selIdx.Get()
					if idx < 0 || idx >= n {
						return
					}
					pt := series[idx]
					cur := analytics.Currency
					if cur == "" {
						cur = app.Settings.Get().DisplayCurrency
					}
					ui.Row().Style(
						s.Width(s.Fill),
						s.Radius(10),
						s.BorderWidth(1),
						s.BorderColor(theme.ColorBorder),
						s.Background(theme.ColorSurfaceMuted),
						s.Padding(8, 12),
						s.Align(s.Center),
						s.Justify(s.SpaceBetween),
						s.Wrap(true),
						s.Gap(12),
					).Children(func() {
						ui.Text(pt.Date).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(theme.ColorTextPrimary), theme.FontMono)
						ui.Row().Style(s.Gap(14), s.Wrap(true)).Children(func() {
							ui.Text(fmt.Sprintf("净值 %.4f", pt.NAV)).Style(s.FontSize(12), s.TextColor(theme.ColorTextPrimary), theme.FontMono)
							ui.Text("总资产 "+domain.FormatCurrency(pt.Total, cur)).Style(s.FontSize(12), s.TextColor(theme.ColorTextSecondary), theme.FontMono, privacyBlurAttr(app))
							ui.Text("TWR "+domain.FormatSignedPercent(pt.TWR*100, 2)).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(theme.ColorTextPrimary), theme.FontMono)
							ui.Text("回撤 "+domain.FormatPercent(pt.Drawdown*100, 2)).Style(s.FontSize(12), s.TextColor(theme.ColorRedText), theme.FontMono)
						})
					})
				})

				chart.Plot(chart.Axes{Left: yScale.Ticks(4), Gap: 8}, func(area ui.Element) {
					area.Draw(func(p *ui.Painter, r ui.Rect) {
						p.FillPath(chart.Area(r, xs, baseYs, ys, chart.CurveLinear), fillColor)
						p.StrokePath(chart.Line(r, xs, ys, chart.CurveLinear), 2, lineColor)
						if len(secYs) == n {
							p.StrokePath(chart.Line(r, xs, secYs, chart.CurveLinear), 1.5, theme.ColorIndigoText)
						}
					})
					chart.Select(area, chart.Selection{
						Index: selIdx,
						Xs:    func() []float32 { return xs },
						Label: "收益走势图",
						Describe: func(i int) string {
							if i < 0 || i >= n {
								return ""
							}
							return fmt.Sprintf("%s 净值 %.4f", series[i].Date, series[i].NAV)
						},
					})
					ui.Dynamic(func() {
						if i := selIdx.Get(); i >= 0 && i < n {
							chart.RuleX(xs[i], 1).Style(s.Background(theme.ColorInputHover))
							chart.Point(xs[i], ys[i], 8, 8).Style(
								s.Radius(4),
								s.Background(lineColor),
								s.BorderWidth(2),
								s.BorderColor(theme.ColorWhite),
							)
						}
					})
				}).Style(s.Width(s.Fill), s.Height(220))
			})

			// Benchmark Summary Bar (when active)
			ui.Dynamic(func() {
				a := app.Phase3.Analytics.Get()
				if a == nil || a.Benchmark == nil {
					return
				}
				b := a.Benchmark
				ui.Row().Style(
					s.Width(s.Fill),
					s.Radius(10),
					s.Background(theme.ColorIndigoBg),
					s.Padding(8, 14),
					s.Align(s.Center),
					s.Justify(s.SpaceBetween),
					s.Wrap(true),
					s.Gap(12),
				).Children(func() {
					ui.Text("基准对比 · "+b.Name).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(theme.ColorIndigoText))
					if b.Error != "" {
						ui.Text(b.Error).Style(s.FontSize(11), s.TextColor(theme.ColorRedText))
					} else {
						ui.Text(fmt.Sprintf("基准收益 %s · 超额收益 %s · Beta %s",
							formatOptPct(b.Return),
							formatOptPct(b.ExcessReturn),
							formatOptNum(b.Beta),
						)).Style(s.FontSize(12), s.TextColor(theme.ColorIndigoText))
					}
				})
			})

			// Metrics Grid (TWR, XIRR, MaxDrawdown, Sharpe, Sortino, Volatility)
			ui.Dynamic(func() {
				a := app.Phase3.Analytics.Get()
				if a == nil {
					return
				}
				m := a.Metrics
				ui.Box().Style(
					s.Width(s.Fill),
					s.Columns(s.Repeat(3, s.Fr(1))),
					s.Gap(10),
				).Children(func() {
					metricTile("时间加权收益 (TWR)", formatOptPct(m.TWR))
					metricTile("内部收益率 (XIRR)", formatOptPct(m.XIRR))
					metricTile("最大回撤", formatOptPct(m.MaxDrawdown))
					metricTile("夏普比率 (Sharpe)", formatOptNum(m.SharpeRatio))
					metricTile("索提诺比率 (Sortino)", formatOptNum(m.SortinoRatio))
					metricTile("年化波动率", formatOptPct(m.Volatility))
				})
			})
		})
	})
}

func chartModeBtn(label, mode string, app *state.AppState) {
	ui.Button(label).Style(
		s.Height(26),
		s.Radius(8),
		s.Padding(0, 10),
		s.FontSize(11),
		s.FontWeight(s.Medium),
		s.Background(func() s.Color {
			if app.Phase3.ChartMode.Get() == mode {
				return theme.ColorSurface
			}
			return s.Transparent
		}),
		s.TextColor(func() s.Color {
			if app.Phase3.ChartMode.Get() == mode {
				return theme.ColorTextPrimary
			}
			return theme.ColorTextMuted
		}),
	).OnClick(func() {
		app.Phase3.ChartMode.Set(mode)
	})
}

func metricTile(label, value string) {
	ui.Column().Style(
		s.Radius(12),
		s.BorderWidth(1),
		s.BorderColor(theme.ColorBorderLight),
		s.Background(theme.ColorSurfaceMuted),
		s.Padding(12, 14),
		s.Gap(4),
	).Children(func() {
		ui.Text(label).Style(s.FontSize(11), s.TextColor(theme.ColorTextSubtle))
		ui.Text(value).Style(s.FontSize(16), s.FontWeight(s.Semibold), s.TextColor(theme.ColorTextPrimary))
	})
}

func formatOptPct(v *float64) string {
	if v == nil || math.IsNaN(*v) || math.IsInf(*v, 0) {
		return "--"
	}
	return domain.FormatSignedPercent(*v*100, 2)
}

func formatOptNum(v *float64) string {
	if v == nil || math.IsNaN(*v) || math.IsInf(*v, 0) {
		return "--"
	}
	return fmt.Sprintf("%.2f", *v)
}
