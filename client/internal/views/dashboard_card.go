package views

import (
	"fmt"

	"portfolio-management/client/internal/api"
	"portfolio-management/client/internal/domain"
	"portfolio-management/client/internal/state"
	"portfolio-management/client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"
	"github.com/shopspring/decimal"
)

// DashboardCardView renders the left overview card matching web/src/components/Dashboard.tsx.
func DashboardCardView(app *state.AppState) {
	hoveredSlice := ui.NewSignal(-1)

	ui.Column().Style(theme.CardStyle, s.Width(s.Fill), s.Padding(24), s.Gap(18)).Children(func() {
		// Top Header: 总资产净值 + 累计投入
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
			ui.Text("总资产净值").Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(theme.ColorTextMuted))
			ui.Text(func() string {
				cur := app.Settings.Get().DisplayCurrency
				return "累计投入 " + domain.FormatCurrencyDecimal(app.TotalPrincipalDisplay(), cur)
			}).Style(
				s.FontSize(12),
				theme.FontMono,
				s.TextColor(theme.ColorTextSubtle),
				privacyBlurAttr(app),
			)
		})

		// Hero Total Value + Profit Pill + Dimension Switcher
		ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
			ui.Text(func() string {
				total := app.TotalHoldingsDisplay().Add(app.TotalFundsDisplay())
				return domain.FormatCurrencyDecimal(total, app.Settings.Get().DisplayCurrency)
			}).Style(
				s.FontSize(34),
				s.FontWeight(s.Bold),
				theme.FontMono,
				s.TextColor(theme.ColorTextPrimary),
				privacyBlurAttr(app),
			)

			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(10), s.Wrap(true)).Children(func() {
				// Profit Pill Badge
				ui.Dynamic(func() {
					total := app.TotalHoldingsDisplay().Add(app.TotalFundsDisplay())
					principal := app.TotalPrincipalDisplay()
					profit := total.Sub(principal)
					cur := app.Settings.Get().DisplayCurrency
					retPct := 0.0
					if principal.IsPositive() {
						retPct = profit.Div(principal).InexactFloat64() * 100
					}
					arrow := "↗"
					if profit.IsNegative() {
						arrow = "↘"
					}
					fg, bg := profitBadgeColors(app, profit)
					ui.Row().Style(
						s.Background(bg),
						s.Radius(999),
						s.Padding(4, 10),
						s.Align(s.Center),
						s.Gap(4),
					).Children(func() {
						ui.Text(fmt.Sprintf("%s %s (%s)", arrow, domain.FormatSignedPercent(retPct, 2), domain.FormatSignedCurrency(profit, cur))).Style(
							s.FontSize(12),
							s.FontWeight(s.Medium),
							theme.FontMono,
							s.TextColor(fg),
							privacyBlurAttr(app),
						)
					})
				})

				// Dimension Segmented Switcher: 资产大类 | 标签透视
				ui.Row().Style(s.Background(theme.ColorSegmentBg), s.Radius(10), s.Padding(3), s.Gap(2)).Children(func() {
					dashTabBtn("资产大类", "assets", app)
					dashTabBtn("标签透视", "tags", app)
				})
			})
		})

		// Tab 1: Centered GPU Donut Chart + 2-Col Mini-Card Grid
		ui.Show(func() bool { return app.P0.DashboardTab.Get() != "tags" }, func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(18), s.Align(s.Center)).Children(func() {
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

				const donutSize float32 = 212
				donut := ui.Column().Style(
					s.Width(donutSize),
					s.Height(donutSize),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Gap(2),
				)
				donut.Draw(func(p *ui.Painter, r ui.Rect) {
					_, vals, colors := sliceMeta()
					cx, cy := r.X+r.W/2, r.Y+r.H/2
					outer := min(r.W, r.H)/2 - 8
					inner := outer * 0.68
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
							rad = outer + 5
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
					cx, cy := donutSize/2, donutSize/2
					outer := donutSize/2 - 8
					inner := outer * 0.68
					if idx, ok := chart.SliceAt(slices, x-cx, y-cy, inner, outer+5); ok {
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

				// Center Overlay Text inside Donut
				donut.Children(func() {
					ui.Dynamic(func() {
						ids, _, _ := sliceMeta()
						hov := hoveredSlice.Get()
						if hov >= 0 && hov < len(ids) {
							id := ids[hov]
							info := api.AssetDefinitions[id]
							totalH := app.TotalHoldingsDisplay()
							val := app.AssetsByCategory()[id]
							pct := 0.0
							if totalH.IsPositive() {
								pct = val.Div(totalH).InexactFloat64() * 100
							}
							ui.Text(fmt.Sprintf("%.1f%%", pct)).Style(s.FontSize(22), s.FontWeight(s.Bold), theme.FontMono, s.TextColor(theme.ColorTextPrimary))
							ui.Text(info.Name).Style(s.FontSize(11), s.TextColor(theme.ColorTextSubtle))
							return
						}
						total := app.TotalHoldingsDisplay().Add(app.TotalFundsDisplay())
						principal := app.TotalPrincipalDisplay()
						profit := total.Sub(principal)
						retPct := 0.0
						if principal.IsPositive() {
							retPct = profit.Div(principal).InexactFloat64() * 100
						}
						ui.Text(domain.FormatSignedPercent(retPct, 2)).Style(
							s.FontSize(22),
							s.FontWeight(s.Bold),
							theme.FontMono,
							s.TextColor(profitColor(app, profit)),
							privacyBlurAttr(app),
						)
						ui.Text("累计收益").Style(s.FontSize(11), s.TextColor(theme.ColorTextSubtle))
					})
				})

				// 2-Column Asset Mini-Card Grid (matching image.png)
				ui.Dynamic(func() {
					assets := app.AssetsByCategory()
					totalHoldings := app.TotalHoldingsDisplay()
					cur := app.Settings.Get().DisplayCurrency
					activeFilter := app.HoldingsAssetFilter.Get()

					ui.Box().Style(
						s.Width(s.Fill),
						s.Columns(s.Repeat(2, s.Fr(1))),
						s.Gap(10),
					).Children(func() {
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
							barPct := pct
							if barPct > 100 {
								barPct = 100
							}

							ui.Column().Style(
								s.Width(s.Fill),
								s.Radius(12),
								s.BorderWidth(1),
								s.BorderColor(func() s.Color {
									if isActive {
										return theme.ColorPrimaryBg
									}
									return theme.ColorBorderLight
								}),
								s.Background(func() s.Color {
									if isActive {
										return theme.ColorSurface
									}
									return theme.ColorSurfaceMuted
								}),
								s.Padding(10, 12),
								s.Gap(6),
								s.Hover(s.BorderColor(theme.ColorBorder)),
							).OnClick(func() {
								if app.HoldingsAssetFilter.Get() == string(assetID) {
									app.HoldingsAssetFilter.Set("all")
								} else {
									app.HoldingsAssetFilter.Set(string(assetID))
								}
							}).Children(func() {
								ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
									ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
										ui.Box().Style(s.Width(7), s.Height(7), s.Radius(4), s.Background(s.Hex(info.ColorHex)))
										ui.Text(info.Name).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(theme.ColorTextPrimary))
									})
									ui.Text(fmt.Sprintf("%.2f%%", pct)).Style(
										s.FontSize(12),
										s.FontWeight(s.Semibold),
										theme.FontMono,
										s.TextColor(theme.ColorTextPrimary),
									)
								})

								ui.Text(domain.FormatCurrencyDecimal(val, cur)).Style(
									s.FontSize(11),
									theme.FontMono,
									s.TextColor(theme.ColorTextSubtle),
									privacyBlurAttr(app),
								)

								// Thin Progress Bar
								ui.Box().Style(s.Width(s.Fill), s.Height(4), s.Radius(999), s.Background(theme.ColorBorderLight)).Children(func() {
									if barPct > 0 {
										ui.Box().Style(
											s.Width(s.Percent(float32(barPct))),
											s.Height(4),
											s.Radius(999),
											s.Background(s.Hex(info.ColorHex)),
										)
									}
								})
							})
						}
					})
				})
			})
		})

		// Tab 2: Tag Breakdown View
		ui.Show(func() bool { return app.P0.DashboardTab.Get() == "tags" }, func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				ui.Dynamic(func() {
					cur := app.Settings.Get().DisplayCurrency
					bd := domain.ComputeTagBreakdown(
						app.Holdings.Get(),
						app.P0.Tags.Get(),
						app.P0.TagTargets.Get(),
						cur,
						app.ExchangeRates.Get(),
						app.Settings.Get().DriftThreshold,
					)
					if len(bd.Items) == 0 {
						ui.Column().Style(s.Width(s.Fill), s.Padding(20), s.Align(s.Center), s.Gap(8)).Children(func() {
							ui.Text("暂未配置持仓标签").Style(s.FontSize(13), s.TextColor(theme.ColorTextSubtle))
							ui.Button("前往标签管理").Style(theme.BtnSecondaryStyle, s.Height(30), s.FontSize(12)).OnClick(func() {
								app.P0.ShowTagManager.Set(true)
							})
						})
						return
					}

					activeTag := app.P0.HoldingsTagFilter.Get()
					for _, item := range bd.Items {
						it := item
						colHex := it.Tag.Color
						if colHex == "" {
							colHex = "#4F46E5"
						}
						isActive := activeTag == it.Tag.ID
						ui.Row().Style(
							s.Width(s.Fill),
							s.Radius(10),
							s.BorderWidth(1),
							s.BorderColor(func() s.Color {
								if isActive {
									return theme.ColorIndigoBorder
								}
								return theme.ColorBorderLight
							}),
							s.Background(func() s.Color {
								if isActive {
									return theme.ColorIndigoBg
								}
								return theme.ColorSurfaceMuted
							}),
							s.Padding(8, 12),
							s.Align(s.Center),
							s.Justify(s.SpaceBetween),
							s.Gap(8),
						).OnClick(func() {
							if app.P0.HoldingsTagFilter.Get() == it.Tag.ID {
								app.P0.HoldingsTagFilter.Set("all")
							} else {
								app.P0.HoldingsTagFilter.Set(it.Tag.ID)
							}
						}).Children(func() {
							ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
								ui.Box().Style(s.Width(9), s.Height(9), s.Radius(5), s.Background(s.Hex(colHex)))
								ui.Text(it.Tag.Name).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(theme.ColorTextPrimary))
								if it.TargetPct > 0 {
									ui.Text(fmt.Sprintf("目标 %.0f%%", it.TargetPct)).Style(s.FontSize(10), s.TextColor(theme.ColorTextSubtle))
								}
							})
							ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
								ui.Text(domain.FormatCurrencyDecimal(it.Value, cur)).Style(s.FontSize(12), theme.FontMono, s.TextColor(theme.ColorTextSecondary), privacyBlurAttr(app))
								ui.Text(fmt.Sprintf("%.1f%%", it.ActualPct)).Style(s.FontSize(12), s.FontWeight(s.Semibold), theme.FontMono, s.TextColor(theme.ColorTextPrimary))
							})
						})
					}
					if bd.UntaggedCount > 0 {
						ui.Text(fmt.Sprintf("另有 %d 项未打标持仓（市值 %s）", bd.UntaggedCount, domain.FormatCurrencyDecimal(bd.UntaggedValue, cur))).Style(
							s.FontSize(11),
							s.TextColor(theme.ColorTextSubtle),
						)
					}
				})
			})
		})

		// Bottom Independent Available Funds Sub-Card (matching image.png)
		ui.Column().Style(
			s.Width(s.Fill),
			s.Radius(14),
			s.BorderWidth(1),
			s.BorderColor(theme.ColorBorderLight),
			s.Background(theme.ColorSurfaceMuted),
			s.Padding(12, 14),
			s.Gap(10),
		).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).OnClick(func() {
				app.P0.ShowFundTxModal.Set(true)
			}).Children(func() {
				ui.Text("可用资金").Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(theme.ColorTextMuted))
				ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
					ui.Text(func() string {
						cur := app.Settings.Get().DisplayCurrency
						return domain.FormatCurrencyDecimal(app.TotalFundsDisplay(), cur)
					}).Style(
						s.FontSize(13),
						s.FontWeight(s.Semibold),
						theme.FontMono,
						s.TextColor(theme.ColorTextPrimary),
						privacyBlurAttr(app),
					)
					ui.Text("▾").Style(s.FontSize(11), s.TextColor(theme.ColorTextSubtle))
				})
			})

			ui.Box().Style(s.Width(s.Fill), s.Columns(s.Repeat(4, s.Fr(1))), s.Gap(6)).Children(func() {
				fundActionButton("+ 转入", "transfer_in", app)
				fundActionButton("↗ 转出", "transfer_out", app)
				fundActionButton("⇄ 划转", "transfer", app)
				fundActionButton("⇆ 换汇", "convert", app)
			})
		})
	})
}

func dashTabBtn(label, value string, app *state.AppState) {
	ui.Button(label).Style(
		s.Height(26),
		s.Radius(8),
		s.Padding(0, 10),
		s.FontSize(11),
		s.FontWeight(s.Medium),
		s.Background(func() s.Color {
			if app.P0.DashboardTab.Get() == value {
				return theme.ColorSurface
			}
			return s.Transparent
		}),
		s.TextColor(func() s.Color {
			if app.P0.DashboardTab.Get() == value {
				return theme.ColorTextPrimary
			}
			return theme.ColorTextMuted
		}),
	).OnClick(func() {
		app.P0.DashboardTab.Set(value)
	})
}

func fundActionButton(label, op string, app *state.AppState) {
	ui.Button(label).Style(
		theme.BtnSecondaryStyle,
		s.Width(s.Fill),
		s.Height(32),
		s.Radius(10),
		s.FontSize(12),
		s.FontWeight(s.Medium),
		s.Padding(0, 6),
	).OnClick(func() {
		app.FundModalOp.Set(op)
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

func profitBadgeColors(app *state.AppState, val decimal.Decimal) (fg s.Color, bg s.Color) {
	if val.IsZero() {
		return theme.ColorTextSubtle, theme.ColorPillBg
	}
	redUp := app.Settings.Get().ColorScheme == "red-up"
	if val.IsPositive() {
		if redUp {
			return theme.ColorRedText, theme.ColorRedBg
		}
		return theme.ColorEmeraldText, theme.ColorEmeraldBg
	}
	if redUp {
		return theme.ColorEmeraldText, theme.ColorEmeraldBg
	}
	return theme.ColorRedText, theme.ColorRedBg
}

func privacyBlurAttr(app *state.AppState) s.Attr {
	return s.Blur(func() float32 {
		if app.PrivacyMode.Get() {
			return 7
		}
		return 0
	})
}
