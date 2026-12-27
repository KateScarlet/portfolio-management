package views

import (
	"fmt"

	"portfolio-management/client/internal/api"
	"portfolio-management/client/internal/domain"
	"portfolio-management/client/internal/state"
	"portfolio-management/client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// RebalanceCardView renders the right rebalance panel matching web/src/components/RebalancePanel.tsx.
func RebalanceCardView(app *state.AppState) {
	expandedAsset := ui.NewSignal("")

	ui.Column().Style(theme.CardStyle, s.Width(s.Fill), s.Padding(24), s.Gap(16)).Children(func() {
		// Header: 再平衡建议 + ±5% 漂移 + Mode Switcher
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12), s.Wrap(true)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text("再平衡建议").Style(s.FontSize(16), s.FontWeight(s.Semibold), s.TextColor(theme.ColorTextPrimary))
				ui.Text(func() string {
					return fmt.Sprintf("±%.0f%% 漂移", app.Settings.Get().DriftThreshold)
				}).Style(
					s.FontSize(11),
					s.FontWeight(s.Medium),
					theme.FontMono,
					s.TextColor(theme.ColorTextMuted),
					s.Background(theme.ColorPillBg),
					s.Radius(999),
					s.Padding(3, 9),
				)
			})

			// Mode Segmented Control: 标准买卖 | 只买不卖 | 提现减仓
			ui.Row().Style(s.Background(theme.ColorSegmentBg), s.Radius(10), s.Padding(3), s.Gap(2)).Children(func() {
				rebalanceModeButton("标准买卖", domain.RebalanceStandard, app)
				rebalanceModeButton("只买不卖", domain.RebalanceBuyOnly, app)
				rebalanceModeButton("提现减仓", domain.RebalanceSellOnly, app)
			})
		})

		// Available Funds Hint Banner (matching image.png blue banner)
		ui.Dynamic(func() {
			avail := app.TotalFundsDisplay()
			if !avail.IsPositive() {
				return
			}
			cur := app.Settings.Get().DisplayCurrency
			ui.Row().Style(
				s.Width(s.Fill),
				s.Radius(12),
				s.BorderWidth(1),
				s.BorderColor(s.Hex("#BAE6FD")),
				s.Background(s.Hex("#F0F9FF")),
				s.Padding(10, 14),
				s.Align(s.Center),
				s.Justify(s.SpaceBetween),
				s.Gap(10),
				s.Wrap(true),
			).Children(func() {
				ui.Text("✦ 可用资金 "+domain.FormatCurrencyDecimal(avail, cur)+"，可优先只买不卖降低偏离").Style(
					s.FontSize(12),
					s.FontWeight(s.Medium),
					s.TextColor(s.Hex("#0369A1")),
					privacyBlurAttr(app),
				)
				ui.Button("使用可用资金").Style(
					s.Height(28),
					s.Radius(8),
					s.Padding(0, 12),
					s.FontSize(11),
					s.FontWeight(s.Medium),
					s.Background(theme.ColorSurface),
					s.TextColor(s.Hex("#0369A1")),
					s.BorderWidth(1),
					s.BorderColor(s.Hex("#BAE6FD")),
				).OnClick(func() {
					app.RebalanceMode.Set(domain.RebalanceBuyOnly)
					app.RebalanceCashInput.Set(avail.StringFixed(2))
				})
			})
		})

		// Cash Input Bar (only shown in 只买不卖 or 提现减仓 modes)
		ui.Show(func() bool {
			m := app.RebalanceMode.Get()
			return m == domain.RebalanceBuyOnly || m == domain.RebalanceSellOnly
		}, func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Wrap(true)).Children(func() {
				ui.Text(func() string {
					if app.RebalanceMode.Get() == domain.RebalanceSellOnly {
						return "计划提现金额"
					}
					return "新增投入资金"
				}).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(theme.ColorTextMuted))

				ui.TextInput(app.RebalanceCashInput).
					Placeholder("输入金额").
					Style(theme.InputStyle, s.Width(160), s.Height(34))

				ui.Show(func() bool { return app.RebalanceMode.Get() == domain.RebalanceBuyOnly }, func() {
					ui.Button("填入可用资金").Style(theme.BtnSecondaryStyle, s.Height(34), s.FontSize(12)).OnClick(func() {
						avail := app.TotalFundsDisplay()
						if avail.IsPositive() {
							app.RebalanceCashInput.Set(avail.StringFixed(2))
						}
					})
				})
			})
		})

		// Dynamic Rebalance Plan Body
		ui.Dynamic(func() {
			cfg := app.Settings.Get()
			cur := cfg.DisplayCurrency
			plan := domain.ComputeRebalancePlan(domain.ComputeRebalanceInput{
				Assets:          app.AssetsByCategory(),
				Total:           app.TotalHoldingsDisplay(),
				DriftThreshold:  cfg.DriftThreshold,
				TargetPcts:      cfg.TargetPcts,
				Mode:            app.RebalanceMode.Get(),
				CashAmount:      app.RebalanceCashInput.Get(),
				Holdings:        app.Holdings.Get(),
				ExchangeRates:   app.ExchangeRates.Get(),
				DisplayCurrency: cur,
			})

			// Healthy Status Banner (matching image.png green banner)
			if plan.AllBalanced {
				ui.Row().Style(
					s.Width(s.Fill),
					s.Radius(12),
					s.BorderWidth(1),
					s.BorderColor(s.Hex("#BBF7D0")),
					s.Background(s.Hex("#F0FDF4")),
					s.Padding(10, 14),
					s.Align(s.Center),
					s.Gap(8),
				).Children(func() {
					ui.Text("✓ 资产比例健康，无需调整").Style(
						s.FontSize(12),
						s.FontWeight(s.Medium),
						s.TextColor(s.Hex("#15803D")),
					)
				})
			}

			// Asset Cards
			ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
				expID := expandedAsset.Get()
				for _, item := range plan.Items {
					it := item
					if it.CurrentValue.IsZero() && it.TargetPct == 0 {
						continue
					}
					info := api.AssetDefinitions[it.ID]

					actionLabel := "保持"
					badgeBg := theme.ColorPillBg
					badgeFg := theme.ColorTextMuted
					borderCol := theme.ColorBorderLight
					if it.Action == domain.ActionBuy {
						actionLabel = "买入 " + domain.FormatCurrencyDecimal(it.SuggestedDelta.Abs(), cur)
						badgeBg = theme.ColorEmeraldBg
						badgeFg = theme.ColorEmeraldText
						borderCol = s.Hex("#A7F3D0")
					} else if it.Action == domain.ActionSell {
						actionLabel = "卖出 " + domain.FormatCurrencyDecimal(it.SuggestedDelta.Abs(), cur)
						badgeBg = theme.ColorRedBg
						badgeFg = theme.ColorRedText
						borderCol = s.Hex("#FECACA")
					}

					barPct := it.CurrentPct
					if barPct > 100 {
						barPct = 100
					}
					targetTickPct := it.TargetPct
					if targetTickPct > 100 {
						targetTickPct = 100
					}
					isExp := expID == string(it.ID)

					ui.Column().Style(
						s.Width(s.Fill),
						s.Radius(14),
						s.BorderWidth(1),
						s.BorderColor(borderCol),
						s.Background(theme.ColorSurface),
						s.Padding(14, 16),
						s.Gap(10),
					).OnClick(func() {
						if expandedAsset.Get() == string(it.ID) {
							expandedAsset.Set("")
						} else {
							expandedAsset.Set(string(it.ID))
						}
					}).Children(func() {
						// Top Row: Chevron + AssetIcon + Name/Value + Status Pill
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
							ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
								chev := "›"
								if isExp {
									chev = "⌄"
								}
								ui.Text(chev).Style(s.FontSize(14), s.TextColor(theme.ColorTextHint))
								assetIconBox(it.ID, 32)
								ui.Column().Style(s.Gap(2)).Children(func() {
									ui.Text(info.Name).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(theme.ColorTextPrimary))
									ui.Text(domain.FormatCurrencyDecimal(it.CurrentValue, cur)).Style(
										s.FontSize(11),
										theme.FontMono,
										s.TextColor(theme.ColorTextSubtle),
										privacyBlurAttr(app),
									)
								})
							})

							ui.Row().Style(s.Background(badgeBg), s.Radius(999), s.Padding(4, 12)).Children(func() {
								ui.Text(actionLabel).Style(
									s.FontSize(11),
									s.FontWeight(s.Medium),
									theme.FontMono,
									s.TextColor(badgeFg),
									privacyBlurAttr(app),
								)
							})
						})

						// Progress Bar with Target Tick Marker (GPU Painter, matching image.png)
						fillColor := s.Hex(info.ColorHex)
						curPctVal := float32(barPct / 100.0)
						tgtPctVal := float32(targetTickPct / 100.0)
						barBox := ui.Box().Style(s.Width(s.Fill), s.Height(14))
						barBox.Draw(func(p *ui.Painter, r ui.Rect) {
							trackY := r.Y + (r.H-6)/2
							p.Fill(ui.Rect{X: r.X, Y: trackY, W: r.W, H: 6}, theme.ColorBorderLight, 3)
							if curPctVal > 0 {
								fw := r.W * curPctVal
								if fw < 6 {
									fw = 6
								}
								p.Fill(ui.Rect{X: r.X, Y: trackY, W: fw, H: 6}, fillColor, 3)
							}
							if tgtPctVal > 0 && tgtPctVal < 1 {
								tx := r.X + r.W*tgtPctVal - 1
								p.Fill(ui.Rect{X: tx, Y: r.Y + 1, W: 2, H: r.H - 2}, theme.ColorTextSubtle, 1)
							}
						})

						// Bottom Row: 当前 % | 目标 %
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
							ui.Text(fmt.Sprintf("当前 %.1f%%", it.CurrentPct)).Style(s.FontSize(11), theme.FontMono, s.TextColor(theme.ColorTextSubtle))
							ui.Text(fmt.Sprintf("目标 %.0f%%", it.TargetPct)).Style(s.FontSize(11), theme.FontMono, s.TextColor(theme.ColorTextSubtle))
						})

						// Holding-level Suggestions (shown when expanded or when actionable)
						if (isExp || it.Action != domain.ActionKeep) && len(it.HoldingSuggestions) > 0 {
							ui.Column().Style(
								s.Width(s.Fill),
								s.Padding(8, 0, 0, 0),
								s.BorderWidth(1, 0, 0, 0),
								s.BorderColor(theme.ColorBorderLight),
								s.Gap(4),
							).Children(func() {
								for _, hs := range it.HoldingSuggestions {
									sug := hs
									verb := "买"
									if it.Action == domain.ActionSell {
										verb = "卖"
									}
									detail := fmt.Sprintf("%s %s", verb, domain.FormatCurrencyDecimal(sug.AmountDisplay, cur))
									if sug.EstimatedShares.IsPositive() {
										detail += fmt.Sprintf(" · 约 %s 份", domain.FormatShares(sug.EstimatedShares.String()))
									}
									ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
										ui.Text(sug.Name).Style(s.FontSize(11), s.TextColor(theme.ColorTextSecondary))
										ui.Text(detail).Style(s.FontSize(11), s.FontWeight(s.Medium), theme.FontMono, s.TextColor(badgeFg), privacyBlurAttr(app))
									})
								}
							})
						}
					})
				}
			})
		})
	})
}

func rebalanceModeButton(label string, mode domain.RebalanceMode, app *state.AppState) {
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
