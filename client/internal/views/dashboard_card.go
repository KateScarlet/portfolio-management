package views

import (
	"portfolio-management/client/internal/api"
	"portfolio-management/client/internal/domain"
	"portfolio-management/client/internal/state"
	"portfolio-management/client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"
	"github.com/shopspring/decimal"
)

func privacyBlurAttr(app *state.AppState) s.Attr {
	return s.Blur(func() float32 {
		if app.PrivacyMode.Get() {
			return 7
		}
		return 0
	})
}

func profitColor(app *state.AppState, val decimal.Decimal) s.Color {
	if val.IsZero() {
		return theme.ColorTextSubtle
	}
	redUp := app.Settings.Get().ColorScheme == "red-up"
	if val.IsPositive() {
		if redUp {
			return theme.ColorRedFill
		}
		return theme.ColorEmeraldFill
	}
	if redUp {
		return theme.ColorEmeraldFill
	}
	return theme.ColorRedFill
}

// DashboardCardView renders the asset overview card with GPU Donut chart and fund operations.
func DashboardCardView(app *state.AppState) {
	ui.Column().Style(theme.CardStyle, s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		// Card Header
		ui.Row().Style(
			s.Width(s.Fill),
			s.Padding(14, 20),
			s.BorderWidth(0, 0, 1, 0),
			s.BorderColor(theme.ColorBorderLight),
			s.Align(s.Center),
			s.Justify(s.SpaceBetween),
			s.Gap(8),
			s.Wrap(true),
		).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
				ui.Text("资产概览").Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(theme.ColorTextPrimary))
				ui.Row().Style(s.Background(theme.ColorSegmentBg), s.Radius(8), s.Padding(2), s.Gap(2)).Children(func() {
					dashDimBtn("资产类别", "assets", app)
					dashDimBtn("标签维度", "tags", app)
				})
			})
			ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Button("标签管理").Style(theme.BtnGhostStyle, s.Height(26), s.FontSize(11)).OnClick(func() {
					app.P0.TagManagerTab.Set(0)
					app.P0.ShowTagManager.Set(true)
				})
				ui.Text(func() string {
					return app.Settings.Get().DisplayCurrency
				}).Style(
					s.FontSize(11),
					s.FontWeight(s.Medium),
					s.TextColor(theme.ColorTextMuted),
					s.Background(theme.ColorPillBg),
					s.Radius(6),
					s.Padding(3, 8),
				)
			})
		})

		// Body
		ui.Column().Style(s.Width(s.Fill), s.Padding(20), s.Gap(18)).Children(func() {
			// Total Asset Hero Row
			ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
				ui.Text("总资产估值").Style(s.FontSize(12), s.TextColor(theme.ColorTextSubtle))
				ui.Text(func() string {
					total := app.TotalHoldingsDisplay().Add(app.TotalFundsDisplay())
					return domain.FormatCurrencyDecimal(total, app.Settings.Get().DisplayCurrency)
				}).Style(
					s.FontSize(28),
					s.FontWeight(s.Bold),
					s.TextColor(theme.ColorTextPrimary),
					theme.FontMono,
					privacyBlurAttr(app),
				)

				// PnL + Principal + Cash summary row
				ui.Row().Style(s.Width(s.Fill), s.Gap(16), s.Wrap(true), s.Align(s.Center)).Children(func() {
					ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
						ui.Text("累计盈亏").Style(s.FontSize(12), s.TextColor(theme.ColorTextSubtle))
						ui.Text(func() string {
							total := app.TotalHoldingsDisplay().Add(app.TotalFundsDisplay())
							principal := app.TotalPrincipalDisplay()
							pnl := total.Sub(principal)
							cur := app.Settings.Get().DisplayCurrency
							if principal.IsPositive() {
								pct := pnl.Div(principal).InexactFloat64() * 100
								return domain.FormatSignedCurrency(pnl, cur) + " (" + domain.FormatSignedPercent(pct, 2) + ")"
							}
							return domain.FormatSignedCurrency(pnl, cur)
						}).Style(
							s.FontSize(12),
							s.FontWeight(s.Semibold),
							s.TextColor(func() s.Color {
								total := app.TotalHoldingsDisplay().Add(app.TotalFundsDisplay())
								return profitColor(app, total.Sub(app.TotalPrincipalDisplay()))
							}),
							privacyBlurAttr(app),
						)
					})

					ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
						ui.Text("可用资金").Style(s.FontSize(12), s.TextColor(theme.ColorTextSubtle))
						ui.Text(func() string {
							return domain.FormatCurrencyDecimal(app.TotalFundsDisplay(), app.Settings.Get().DisplayCurrency)
						}).Style(
							s.FontSize(12),
							s.FontWeight(s.Medium),
							s.TextColor(theme.ColorTextPrimary),
							privacyBlurAttr(app),
						)
					})
				})
			})

			// Asset Dimension: Donut Chart + Interactive Category Legend
			ui.Show(func() bool { return app.P0.DashboardTab.Get() == "assets" }, func() {
				hoveredSlice := ui.NewSignal(-1)
				ui.Row().Style(s.Width(s.Fill), s.Gap(20), s.Align(s.Center), s.Wrap(true)).Children(func() {
					// Interactive Donut Canvas (hover highlights slice, click filters holdings)
					donut := ui.Box().Style(s.Width(148), s.Height(148))
					sliceMeta := func() ([]api.AssetID, []float64, []s.Color) {
						assets := app.AssetsByCategory()
						var ids []api.AssetID
						var vals []float64
						var colors []s.Color
						for _, id := range api.AssetOrder {
							v := assets[id].InexactFloat64()
							if v > 0 {
								ids = append(ids, id)
								vals = append(vals, v)
								colors = append(colors, s.Hex(api.AssetDefinitions[id].ColorHex))
							}
						}
						return ids, vals, colors
					}
					donut.Draw(func(p *ui.Painter, r ui.Rect) {
						_, vals, colors := sliceMeta()
						cx, cy := r.X+r.W/2, r.Y+r.H/2
						outer := min(r.W, r.H)/2 - 6
						inner := outer * 0.62
						if len(vals) == 0 {
							full := chart.Pie([]float64{1}, 0)
							p.FillPath(chart.Sector(cx, cy, inner, outer, full[0]), theme.ColorSegmentBg)
							return
						}
						slices := chart.Pie(vals, 0.03)
						hov := hoveredSlice.Get()
						for i, sl := range slices {
							rad := outer
							if i == hov {
								rad = outer + 4
							}
							p.FillPath(chart.Sector(cx, cy, inner, rad, sl), colors[i])
						}
					})
					donut.OnPointerMove(func(x, y float32) {
						_, vals, _ := sliceMeta()
						if len(vals) == 0 {
							hoveredSlice.Set(-1)
							return
						}
						slices := chart.Pie(vals, 0.03)
						const cx, cy float32 = 74, 74
						const outer float32 = 68
						const inner float32 = outer * 0.62
						if idx, ok := chart.SliceAt(slices, x-cx, y-cy, inner, outer+4); ok {
							hoveredSlice.Set(idx)
						} else {
							hoveredSlice.Set(-1)
						}
					})
					donut.OnHover(func(in bool) {
						if !in {
							hoveredSlice.Set(-1)
						}
					})
					donut.OnClick(func() {
						ids, _, _ := sliceMeta()
						if idx := hoveredSlice.Get(); idx >= 0 && idx < len(ids) {
							picked := string(ids[idx])
							if app.HoldingsAssetFilter.Get() == picked {
								app.HoldingsAssetFilter.Set("all")
							} else {
								app.HoldingsAssetFilter.Set(picked)
							}
						}
					})
					ui.Effect(func() {
						app.Holdings.Get()
						app.ExchangeRates.Get()
						app.Settings.Get()
						hoveredSlice.Get()
						donut.Repaint()
					})

					// Category Breakdown Legend (click to filter holdings)
					ui.Column().Style(s.Grow(1), s.MinWidth(180), s.Gap(6)).Children(func() {
						ui.Dynamic(func() {
							assets := app.AssetsByCategory()
							totalHoldings := app.TotalHoldingsDisplay()
							cur := app.Settings.Get().DisplayCurrency
							activeFilter := app.HoldingsAssetFilter.Get()

							for _, id := range api.AssetOrder {
								assetID := id
								info := api.AssetDefinitions[assetID]
								val := assets[assetID]
								target := app.Settings.Get().TargetPcts[assetID]
								if val.IsZero() && target == 0 {
									continue
								}
								pct := 0.0
								if totalHoldings.IsPositive() {
									pct = val.Div(totalHoldings).InexactFloat64() * 100
								}
								isActive := activeFilter == string(assetID)

								ui.Row().Style(
									s.Width(s.Fill),
									s.Radius(8),
									s.Padding(6, 8),
									s.Align(s.Center),
									s.Justify(s.SpaceBetween),
									s.Gap(8),
									s.Background(func() s.Color {
										if isActive {
											return theme.ColorSegmentBg
										}
										return s.Transparent
									}),
									s.Hover(s.Background(theme.ColorSurfaceHover)),
								).OnClick(func() {
									if app.HoldingsAssetFilter.Get() == string(assetID) {
										app.HoldingsAssetFilter.Set("all")
									} else {
										app.HoldingsAssetFilter.Set(string(assetID))
									}
								}).Children(func() {
									ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
										assetIconBox(assetID, 22)
										ui.Text(info.Name).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(theme.ColorTextPrimary))
									})
									ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
										ui.Text(domain.FormatCurrencyDecimal(val, cur)).Style(
											s.FontSize(12),
											s.TextColor(theme.ColorTextSecondary),
											privacyBlurAttr(app),
										)
										ui.Text(domain.FormatPercent(pct, 1)).Style(
											s.FontSize(12),
											s.FontWeight(s.Semibold),
											s.TextColor(theme.ColorTextPrimary),
											s.MinWidth(44),
										)
									})
								})
							}
						})
					})
				})
			})

			// Tag Dimension: TagBreakdownView
			ui.Show(func() bool { return app.P0.DashboardTab.Get() == "tags" }, func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
					ui.Dynamic(func() {
						cfg := app.Settings.Get()
						bd := domain.ComputeTagBreakdown(
							app.Holdings.Get(),
							app.P0.Tags.Get(),
							app.P0.TagTargets.Get(),
							cfg.DisplayCurrency,
							app.ExchangeRates.Get(),
							cfg.DriftThreshold,
						)
						if len(bd.Items) == 0 {
							ui.Row().Style(s.Width(s.Fill), s.Padding(16), s.Justify(s.Center), s.Align(s.Center), s.Gap(8)).Children(func() {
								ui.Text("暂无标签配置或持仓打标").Style(s.FontSize(12), s.TextColor(theme.ColorTextSubtle))
								ui.Button("配置标签目标").Style(theme.BtnSecondaryStyle, s.Height(28), s.FontSize(11)).OnClick(func() {
									app.P0.TagManagerTab.Set(1)
									app.P0.ShowTagManager.Set(true)
								})
							})
							return
						}

						activeTag := app.P0.HoldingsTagFilter.Get()
						for _, item := range bd.Items {
							it := item
							col := it.Tag.Color
							if col == "" {
								col = "#4F46E5"
							}
							isAct := activeTag == it.Tag.ID
							ui.Row().Style(
								s.Width(s.Fill),
								s.Radius(10),
								s.Padding(8, 10),
								s.Align(s.Center),
								s.Justify(s.SpaceBetween),
								s.Background(func() s.Color {
									if isAct {
										return theme.ColorSegmentBg
									}
									return theme.ColorSurfaceMuted
								}),
								s.Hover(s.Background(theme.ColorSurfaceHover)),
							).OnClick(func() {
								if app.P0.HoldingsTagFilter.Get() == it.Tag.ID {
									app.P0.HoldingsTagFilter.Set("all")
								} else {
									app.P0.HoldingsTagFilter.Set(it.Tag.ID)
								}
							}).Children(func() {
								ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
									ui.Box().Style(s.Width(9), s.Height(9), s.Radius(5), s.Background(s.Hex(col)))
									ui.Text(it.Tag.Name).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(theme.ColorTextPrimary))
									if it.TargetPct > 0 {
										ui.Text("目标 "+domain.FormatPercent(it.TargetPct, 0)).Style(s.FontSize(11), s.TextColor(theme.ColorTextSubtle))
									}
								})
								ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
									ui.Text(domain.FormatCurrencyDecimal(it.Value, cfg.DisplayCurrency)).Style(s.FontSize(12), s.TextColor(theme.ColorTextSecondary), privacyBlurAttr(app))
									ui.Text(domain.FormatPercent(it.ActualPct, 1)).Style(
										s.FontSize(12),
										s.FontWeight(s.Semibold),
										s.TextColor(func() s.Color {
											if it.OverDrift {
												return theme.ColorRedText
											}
											return theme.ColorTextPrimary
										}),
									)
								})
							})
						}
					})
				})
			})

			// Fund Operations Action Row
			ui.Row().Style(
				s.Width(s.Fill),
				s.Padding(14, 0, 0, 0),
				s.BorderWidth(1, 0, 0, 0),
				s.BorderColor(theme.ColorBorderLight),
				s.Gap(8),
				s.Wrap(true),
			).Children(func() {
				fundOpButton("入金", "transfer_in", app)
				fundOpButton("出金", "transfer_out", app)
				fundOpButton("转账", "transfer", app)
				fundOpButton("换汇", "convert", app)
				ui.Button("流水").Style(
					s.Grow(1),
					s.Height(36),
					s.Radius(10),
					s.BorderWidth(1),
					s.BorderColor(theme.ColorBorder),
					s.Background(theme.ColorSurface),
					s.TextColor(theme.ColorTextSecondary),
					s.FontSize(12),
					s.FontWeight(s.Medium),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Hover(s.BorderColor(theme.ColorInputHover), s.TextColor(theme.ColorTextPrimary)),
				).OnClick(func() {
					app.P0.ShowFundTxModal.Set(true)
				})
			})
		})
	})
}

func dashDimBtn(label, dim string, app *state.AppState) {
	ui.Button(label).Style(
		s.Height(24),
		s.Radius(6),
		s.Padding(0, 8),
		s.FontSize(11),
		s.FontWeight(s.Medium),
		s.Background(func() s.Color {
			if app.P0.DashboardTab.Get() == dim {
				return theme.ColorSurface
			}
			return s.Transparent
		}),
		s.TextColor(func() s.Color {
			if app.P0.DashboardTab.Get() == dim {
				return theme.ColorTextPrimary
			}
			return theme.ColorTextMuted
		}),
	).OnClick(func() {
		app.P0.DashboardTab.Set(dim)
	})
}

func fundOpButton(label, op string, app *state.AppState) {
	ui.Button(label).Style(
		s.Grow(1),
		s.Height(36),
		s.Radius(10),
		s.BorderWidth(1),
		s.BorderColor(theme.ColorBorder),
		s.Background(theme.ColorSurface),
		s.TextColor(theme.ColorTextSecondary),
		s.FontSize(12),
		s.FontWeight(s.Medium),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Hover(s.BorderColor(theme.ColorInputHover), s.TextColor(theme.ColorTextPrimary)),
	).OnClick(func() {
		app.FundModalOp.Set(op)
	})
}
