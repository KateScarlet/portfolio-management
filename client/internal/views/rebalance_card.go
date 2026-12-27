package views

import (
	"fmt"
	"math"

	"portfolio-management/client/internal/domain"
	"portfolio-management/client/internal/state"
	"portfolio-management/client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// RebalanceCardView renders the target allocation vs actual drift & trade suggestions card.
func RebalanceCardView(app *state.AppState) {
	ui.Column().Style(theme.CardStyle, s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		// Header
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
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text("再平衡配置").Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(theme.ColorTextPrimary))
				ui.Text(func() string {
					plan := computeCurrentPlan(app)
					if plan.AllBalanced {
						return "配置均衡"
					}
					return fmt.Sprintf("最大偏离 %.1f%%", plan.MaxDriftPct)
				}).Style(
					s.FontSize(11),
					s.FontWeight(s.Medium),
					s.Radius(6),
					s.Padding(3, 8),
					s.Background(func() s.Color {
						if computeCurrentPlan(app).AllBalanced {
							return theme.ColorEmeraldBg
						}
						return theme.ColorRedBg
					}),
					s.TextColor(func() s.Color {
						if computeCurrentPlan(app).AllBalanced {
							return theme.ColorEmeraldText
						}
						return theme.ColorRedText
					}),
				)
			})

			// Mode switcher
			ui.Row().Style(
				s.Background(theme.ColorSegmentBg),
				s.Radius(10),
				s.Padding(2),
				s.Gap(2),
			).Children(func() {
				rebalanceModeBtn("标准", domain.RebalanceStandard, app)
				rebalanceModeBtn("仅买入", domain.RebalanceBuyOnly, app)
				rebalanceModeBtn("仅卖出", domain.RebalanceSellOnly, app)
			})
		})

		// Body
		ui.Column().Style(s.Width(s.Fill), s.Padding(20), s.Gap(14)).Children(func() {
			// Cash budget / withdrawal input row
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Wrap(true)).Children(func() {
				ui.Text(func() string {
					switch app.RebalanceMode.Get() {
					case domain.RebalanceBuyOnly:
						return "追加买入资金"
					case domain.RebalanceSellOnly:
						return "计划提取金额"
					default:
						return "额外投入资金"
					}
				}).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(theme.ColorTextSecondary))

				ui.TextInput(app.RebalanceCashInput).
					Placeholder("0.00").
					Style(theme.InputStyle, s.Width(140), s.Height(34))

				ui.Button("填入可用资金").Style(theme.BtnGhostStyle, s.Height(32)).OnClick(func() {
					funds := app.TotalFundsDisplay()
					if funds.IsPositive() {
						app.RebalanceCashInput.Set(funds.StringFixed(2))
					}
				})

				ui.Show(func() bool {
					return app.RebalanceMode.Get() == domain.RebalanceBuyOnly
				}, func() {
					ui.Button("无卖出完全平衡").Style(theme.BtnGhostStyle, s.Height(32)).OnClick(func() {
						plan := computeCurrentPlan(app)
						if plan.FullRebalanceCashNeeded.IsPositive() {
							app.RebalanceCashInput.Set(plan.FullRebalanceCashNeeded.StringFixed(2))
						}
					})
				})
			})

			// Allocation rows
			ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
				ui.Dynamic(func() {
					plan := computeCurrentPlan(app)
					cur := app.Settings.Get().DisplayCurrency
					threshold := app.Settings.Get().DriftThreshold

					for _, item := range plan.Items {
						it := item
						overDrift := math.Abs(it.DriftPct) >= threshold

						ui.Column().Style(
							s.Width(s.Fill),
							s.Radius(12),
							s.BorderWidth(1),
							s.BorderColor(func() s.Color {
								if overDrift {
									return s.Hex("#FECACA")
								}
								return theme.ColorBorderLight
							}),
							s.Background(theme.ColorSurfaceMuted),
							s.Padding(10, 14),
							s.Gap(6),
						).Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
								ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
									ui.Box().Style(s.Width(9), s.Height(9), s.Radius(5), s.Background(s.Hex(it.Info.ColorHex)))
									ui.Text(it.Info.Name).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(theme.ColorTextPrimary))
									ui.Text(fmt.Sprintf("目标 %.0f%%", it.TargetPct)).Style(s.FontSize(11), s.TextColor(theme.ColorTextSubtle))
								})

								ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
									ui.Text(fmt.Sprintf("当前 %.1f%% (%s)", it.CurrentPct, domain.FormatSignedPercent(it.DriftPct, 1))).Style(
										s.FontSize(12),
										s.TextColor(func() s.Color {
											if overDrift {
												return theme.ColorRedText
											}
											return theme.ColorTextSecondary
										}),
									)

									actionLabel := "保持"
									actionBg := theme.ColorPillBg
									actionFg := theme.ColorTextMuted
									if it.Action == domain.ActionBuy {
										actionLabel = "买入 " + domain.FormatCurrencyDecimal(it.SuggestedDelta.Abs(), cur)
										actionBg = theme.ColorEmeraldBg
										actionFg = theme.ColorEmeraldText
									} else if it.Action == domain.ActionSell {
										actionLabel = "卖出 " + domain.FormatCurrencyDecimal(it.SuggestedDelta.Abs(), cur)
										actionBg = theme.ColorRedBg
										actionFg = theme.ColorRedText
									}
									ui.Text(actionLabel).Style(
										s.FontSize(11),
										s.FontWeight(s.Semibold),
										s.Background(actionBg),
										s.TextColor(actionFg),
										s.Radius(6),
										s.Padding(3, 8),
										privacyBlurAttr(app),
									)
								})
							})

							// Progress bar showing current percentage
							progress := it.CurrentPct / 100.0
							if progress < 0 {
								progress = 0
							}
							if progress > 1 {
								progress = 1
							}
							ui.ProgressBar(progress).Style(s.Width(s.Fill), s.Height(5))

							// Per-holding trade suggestions
							if len(it.HoldingSuggestions) > 0 {
								ui.Column().Style(
									s.Width(s.Fill),
									s.Padding(6, 8),
									s.Radius(8),
									s.Background(theme.ColorSurface),
									s.Gap(4),
								).Children(func() {
									for _, hs := range it.HoldingSuggestions {
										hSug := hs
										verb := "买"
										if hSug.Action == domain.ActionSell {
											verb = "卖"
										}
										sharesHint := ""
										if hSug.EstimatedShares.IsPositive() {
											sharesHint = " · 约 " + domain.FormatShares(hSug.EstimatedShares.String()) + " 份"
										}
										ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
											ui.Text(hSug.Name).Style(s.FontSize(11), s.TextColor(theme.ColorTextSecondary))
											ui.Text(verb+" "+domain.FormatCurrencyDecimal(hSug.AmountDisplay, cur)+sharesHint).Style(
												s.FontSize(11),
												s.FontWeight(s.Medium),
												s.TextColor(theme.ColorTextPrimary),
												privacyBlurAttr(app),
											)
										})
									}
								})
							}
						})
					}
				})
			})
		})
	})
}

func computeCurrentPlan(app *state.AppState) domain.RebalancePlan {
	assets := app.AssetsByCategory()
	holdingsTotal := app.TotalHoldingsDisplay()
	fundsTotal := app.TotalFundsDisplay()
	settings := app.Settings.Get()
	return domain.ComputeRebalancePlan(domain.ComputeRebalanceInput{
		Assets:              assets,
		Total:               holdingsTotal.Add(fundsTotal),
		AvailableFundsTotal: fundsTotal,
		DriftThreshold:      settings.DriftThreshold,
		TargetPcts:          settings.TargetPcts,
		Mode:                app.RebalanceMode.Get(),
		CashAmount:          app.RebalanceCashInput.Get(),
		Holdings:            app.Holdings.Get(),
		DisplayCurrency:     settings.DisplayCurrency,
		ExchangeRates:       app.ExchangeRates.Get(),
	})
}

func rebalanceModeBtn(label string, mode domain.RebalanceMode, app *state.AppState) {
	ui.Button(label).Style(
		s.Height(26),
		s.Radius(8),
		s.Padding(0, 10),
		s.FontSize(11),
		s.FontWeight(s.Medium),
		s.Background(func() s.Color {
			if app.RebalanceMode.Get() == mode {
				return theme.ColorSurface
			}
			return s.Transparent
		}),
		s.TextColor(func() s.Color {
			if app.RebalanceMode.Get() == mode {
				return theme.ColorTextPrimary
			}
			return theme.ColorTextMuted
		}),
	).OnClick(func() {
		app.RebalanceMode.Set(mode)
	})
}
