package views

import (
	"portfolio-management/client/internal/domain"
	"portfolio-management/client/internal/state"
	"portfolio-management/client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// PortfolioCardGridView renders the customizable 12-column portfolio card grid matching PortfolioCardGrid.tsx.
func PortfolioCardGridView(app *state.AppState) {
	uiCtx := ui.Current()

	ui.Column().Style(s.Width(s.Fill), s.Gap(16)).Children(func() {
		// Layout Editing Banner
		ui.Show(app.EditingLayout, func() {
			ui.Row().Style(
				s.Width(s.Fill),
				s.Radius(14),
				s.BorderWidth(1),
				s.BorderColor(theme.ColorIndigoBorder),
				s.Background(theme.ColorIndigoBg),
				s.Padding(10, 16),
				s.Align(s.Center),
				s.Justify(s.SpaceBetween),
				s.Gap(12),
				s.Wrap(true),
			).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text("使用上下移动与宽窄按钮自定义卡片位置，修改会自动保存到账户配置").Style(
						s.FontSize(12),
						s.FontWeight(s.Medium),
						s.TextColor(theme.ColorIndigoText),
					)
					ui.Show(app.LayoutSaving, func() {
						ui.Text("保存中...").Style(s.FontSize(11), s.TextColor(theme.ColorIndigoText))
					})
				})

				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Button("恢复默认").Style(theme.BtnSecondaryStyle, s.Height(30), s.FontSize(12)).OnClick(func() {
						app.ResetCardLayout(uiCtx)
						if uiCtx != nil {
							uiCtx.Toast("已恢复默认卡片布局")
						}
					})
					ui.PrimaryButton("完成").Style(theme.BtnPrimaryStyle, s.Height(30), s.FontSize(12)).OnClick(func() {
						app.EditingLayout.Set(false)
					})
				})
			})
		})

		// 12-Column Responsive Grid
		dragOverID := ui.NewSignal("")
		ui.Dynamic(func() {
			layout := app.CardLayout.Get()
			editing := app.EditingLayout.Get()

			isDesktop := true
			if uiCtx != nil {
				if sz := uiCtx.Size().Get(); sz.Width > 0 && sz.Width < 1024 {
					isDesktop = false
				}
			}

			gridStyle := s.Of(s.Width(s.Fill), s.Gap(20))
			if isDesktop {
				gridStyle = s.Of(gridStyle, s.Columns(s.Repeat(12, s.Fr(1))))
			} else {
				gridStyle = s.Of(gridStyle, s.Columns(s.Repeat(1, s.Fr(1))))
			}

			ui.Box().Style(gridStyle).Children(func() {
				for idx, item := range layout {
					i := idx
					card := item
					span := 1
					if isDesktop {
						span = domain.CardColSpan(layout, i)
					}
					meta := domain.PortfolioCardMeta[card.ID]

					wrapperAttrs := []s.Attr{
						s.ColumnSpan(span),
						s.Width(s.Fill),
						s.Gap(8),
					}
					if editing {
						wrapperAttrs = append(wrapperAttrs,
							s.Radius(16),
							s.BorderWidth(2),
							s.BorderColor(func() s.Color {
								if dragOverID.Get() == card.ID {
									return theme.ColorIndigoText
								}
								return theme.ColorIndigoBorder
							}),
							s.Background(s.RGBA(238, 242, 255, 0.35)),
							s.Padding(8),
						)
					}

					cardCol := ui.Column().Style(wrapperAttrs...)
					if editing {
						cardCol.Drag(card.ID).
							OnDragOver(func(_ string, over bool) {
								if over {
									dragOverID.Set(card.ID)
								} else if dragOverID.Peek() == card.ID {
									dragOverID.Set("")
								}
							}).
							OnDrop(func(fromID string, _ ui.Point) {
								dragOverID.Set("")
								if fromID != "" && fromID != card.ID {
									app.UpdateCardLayout(uiCtx, domain.ReorderCardLayout(app.CardLayout.Peek(), fromID, card.ID))
								}
							})
					}
					cardCol.Children(func() {
						if editing {
							ui.Row().Style(
								s.Width(s.Fill),
								s.Radius(10),
								s.Background(theme.ColorSurface),
								s.BorderWidth(1),
								s.BorderColor(theme.ColorBorder),
								s.Padding(6, 12),
								s.Align(s.Center),
								s.Justify(s.SpaceBetween),
							).Children(func() {
								ui.Text("⋮⋮ " + meta.Label).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(theme.ColorTextPrimary))
								ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
									ui.Button("↑").Style(theme.BtnGhostStyle, s.Height(26), s.Padding(0, 8)).
										Disabled(i == 0).
										OnClick(func() {
											app.UpdateCardLayout(uiCtx, domain.MoveCardByOffset(layout, card.ID, -1))
										})
									ui.Button("↓").Style(theme.BtnGhostStyle, s.Height(26), s.Padding(0, 8)).
										Disabled(i == len(layout)-1).
										OnClick(func() {
											app.UpdateCardLayout(uiCtx, domain.MoveCardByOffset(layout, card.ID, 1))
										})
									widthLabel := "整行"
									if card.Width == domain.CardWidthFull {
										widthLabel = "半宽"
									}
									ui.Button(widthLabel).Style(theme.BtnGhostStyle, s.Height(26), s.FontSize(11), s.Padding(0, 8)).
										OnClick(func() {
											app.UpdateCardLayout(uiCtx, domain.ToggleCardWidth(layout, card.ID))
										})
								})
							})
						}

						renderPortfolioCard(card.ID, app)
					})
				}
			})
		})
	})
}

func renderPortfolioCard(cardID string, app *state.AppState) {
	switch cardID {
	case domain.CardDashboard:
		DashboardCardView(app)
	case domain.CardRebalance:
		RebalanceCardView(app)
	case domain.CardHoldings:
		HoldingsCardView(app)
	case domain.CardPerformance:
		PerformanceCardView(app)
	case domain.CardHistory:
		HistoryCardView(app)
	}
}
