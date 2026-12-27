package views

import (
	"portfolio-management/client/internal/api"
	"portfolio-management/client/internal/state"
	"portfolio-management/client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// AppShellView renders the authenticated workspace shell with header, scrollable 12-col portfolio grid, and modals.
func AppShellView(app *state.AppState) {
	uiCtx := ui.Current()

	// Alt+P global privacy mode toggle matching web frontend.
	ui.Shortcut(ui.Alt, ui.KeyP, func() {
		app.TogglePrivacyMode()
	})

	// Portfolio selector signal synced with CurrentPortfolio.
	selectedPortfolioName := ui.NewSignal("")
	ui.Watch(app.CurrentPortfolio.Get, func(p, _ *api.Portfolio) {
		if p != nil {
			selectedPortfolioName.Set(p.Name)
		}
	})
	ui.Watch(selectedPortfolioName.Get, func(name, _ string) {
		if name == "" {
			return
		}
		if cur := app.CurrentPortfolio.Peek(); cur != nil && cur.Name == name {
			return
		}
		for _, pf := range app.Portfolios.Peek() {
			if pf.Name == name {
				app.SelectPortfolio(pf, uiCtx)
				break
			}
		}
	})

	ui.Column().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Background(theme.ColorCanvas),
	).Children(func() {
		// Sticky Header Bar matching AppHeader.tsx
		ui.Row().Style(
			s.Width(s.Fill),
			s.MinHeight(60),
			s.Background(theme.ColorSurface),
			s.BorderWidth(0, 0, 1, 0),
			s.BorderColor(theme.ColorBorder),
			s.Justify(s.Center),
			s.Align(s.Center),
			s.Padding(8, 24),
		).Children(func() {
			ui.Row().Style(
				s.Width(s.Fill),
				s.MaxWidth(1280),
				s.Align(s.Center),
				s.Justify(s.SpaceBetween),
				s.Gap(12),
				s.Wrap(true),
			).Children(func() {
				// Left: Brand + ViewMode Switcher + Combined Portfolio Pill
				ui.Row().Style(s.Align(s.Center), s.Gap(14), s.Wrap(true)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
						if logo := theme.LogoSVG(); logo != nil {
							ui.Image(logo).Style(s.Width(26), s.Height(26))
						}
						ui.Text("投资组合管理").Style(
							s.FontSize(15),
							s.FontWeight(s.Semibold),
							s.TextColor(theme.ColorTextPrimary),
						)
					})

					// View Mode Segmented Switcher
					ui.Row().Style(
						s.Background(theme.ColorSegmentBg),
						s.Radius(10),
						s.Padding(3),
						s.Gap(2),
					).Children(func() {
						viewTabButton("组合视图", state.ViewModePortfolio, app)
						viewTabButton("账户视图", state.ViewModeAccount, app)
					})

					ui.Show(func() bool {
						return app.ViewMode.Get() == state.ViewModePortfolio && len(app.Portfolios.Get()) > 0
					}, func() {
						ui.Row().Style(
							s.Align(s.Center),
							s.Background(theme.ColorSurface),
							s.BorderWidth(1),
							s.BorderColor(theme.ColorBorder),
							s.Radius(10),
							s.Padding(2, 4, 2, 4),
							s.Gap(4),
						).Children(func() {
							ui.Select(selectedPortfolioName, func() []string {
								pfs := app.Portfolios.Get()
								names := make([]string, len(pfs))
								for i, pf := range pfs {
									names[i] = pf.Name
								}
								return names
							}).Style(s.MinWidth(130), s.Height(30), s.BorderWidth(0), s.Background(s.Transparent))
							ui.Box().Style(s.Width(1), s.Height(16), s.Background(theme.ColorBorderLight))
							ui.Button("管理").Style(theme.BtnGhostStyle, s.Height(28), s.FontSize(12), s.Padding(0, 8)).OnClick(func() {
								app.P0.ShowPortfolioManager.Set(true)
							})
						})
					})
				})

				// Right: Compact Icon-Only Controls + Divider + User + Logout
				ui.Row().Style(s.Align(s.Center), s.Gap(4), s.Wrap(true)).Children(func() {
					// Privacy toggle icon button
					ui.Row().Style(
						theme.BtnGhostStyle,
						s.Width(32),
						s.Height(32),
						s.Padding(0),
						s.Align(s.Center),
						s.Justify(s.Center),
						s.Background(func() s.Color {
							if app.PrivacyMode.Get() {
								return theme.ColorSegmentBg
							}
							return s.Transparent
						}),
					).Tooltip("隐私模式 (Alt+P)").OnClick(func() {
						app.TogglePrivacyMode()
						if uiCtx != nil {
							if app.PrivacyMode.Get() {
								uiCtx.Toast("已开启隐私遮罩模式 (Alt+P)")
							} else {
								uiCtx.Toast("已关闭隐私遮罩模式")
							}
						}
					}).Children(func() {
						ui.Icon(func() *ui.SVG {
							if app.PrivacyMode.Get() {
								return theme.IconEyeOff()
							}
							return theme.IconEye()
						}).Style(s.Width(16), s.Height(16))
					})

					// Summary modal icon button
					headerSquareIconButton(theme.IconPieChart(), "组合汇总", func() {
						app.OpenSummaryModal(uiCtx)
					})

					// Layout edit toggle icon button
					ui.Show(func() bool { return app.ViewMode.Get() == state.ViewModePortfolio }, func() {
						ui.Row().Style(
							theme.BtnGhostStyle,
							s.Width(32),
							s.Height(32),
							s.Padding(0),
							s.Align(s.Center),
							s.Justify(s.Center),
							s.Background(func() s.Color {
								if app.EditingLayout.Get() {
									return theme.ColorIndigoBg
								}
								return s.Transparent
							}),
							s.TextColor(func() s.Color {
								if app.EditingLayout.Get() {
									return theme.ColorIndigoText
								}
								return theme.ColorTextMuted
							}),
						).Tooltip("调整布局").OnClick(func() {
							app.EditingLayout.Set(!app.EditingLayout.Get())
						}).Children(func() {
							ui.Icon(theme.IconLayoutGrid()).Style(s.Width(16), s.Height(16))
						})
					})

					// Settings icon button
					headerSquareIconButton(theme.IconSettings(), "设置", func() {
						app.Phase3.ShowSettingsModal.Set(true)
					})

					// Admin users icon button
					ui.Show(func() bool {
						u := app.User.Get()
						return u != nil && u.Role == "admin"
					}, func() {
						headerSquareIconButton(theme.IconUsers(), "用户管理", func() {
							app.Phase3.ShowUserManagerModal.Set(true)
						})
					})

					// Subtle vertical divider
					ui.Box().Style(s.Width(1), s.Height(18), s.Background(theme.ColorBorderLight), s.Margin(0, 4))

					// Username badge
					ui.Row().Style(
						s.Background(theme.ColorPillBg),
						s.Radius(8),
						s.Padding(5, 10),
					).Children(func() {
						ui.Text(func() string {
							if u := app.User.Get(); u != nil {
								return u.Username
							}
							return ""
						}).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(theme.ColorTextSecondary))
					})

					headerIconButton(theme.IconLogOut(), "退出", func() {
						app.Logout(uiCtx)
					})
				})
			})
		})

		// Scrollable Main Content Container
		ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1)).Children(func() {
			ui.Column().Style(
				s.Width(s.Fill),
				s.Padding(func() s.Edges {
					if uiCtx != nil {
						if sz := uiCtx.Size().Get(); sz.Width > 0 && sz.Width < 768 {
							return s.Edges{Top: 12, Right: 12, Bottom: 16, Left: 12}
						}
					}
					return s.Edges{Top: 24, Right: 24, Bottom: 32, Left: 24}
				}),
				s.Align(s.Center),
			).Children(func() {
				ui.Column().Style(
					s.Width(s.Fill),
					s.MaxWidth(1280),
					s.Gap(20),
				).Children(func() {
					// Portfolio View (12-column card grid)
					ui.Show(func() bool { return app.ViewMode.Get() == state.ViewModePortfolio }, func() {
						PortfolioCardGridView(app)
					})

					// Account View
					ui.Show(func() bool { return app.ViewMode.Get() == state.ViewModeAccount }, func() {
						AccountViewPanel(app)
					})
				})
			})
		})
	})

	// Mount dialogs at shell root
	MountPhase2Modals(app)
	MountSummaryModal(app)
	MountSettingsModal(app)
	MountUserManagerModal(app)
	MountPortfolioManagerModal(app)
	MountTagsModals(app)
	MountHoldingsAdvancedModals(app)
	MountFundTransactionsModal(app)
	MountConfirmDialog(app)
}

func headerIconButton(svg *ui.SVG, label string, onClick func()) {
	ui.Row().Style(
		theme.BtnGhostStyle,
		s.Height(32),
		s.Padding(0, 10),
		s.Gap(5),
	).OnClick(onClick).Children(func() {
		if svg != nil {
			ui.Icon(svg).Style(s.Width(14), s.Height(14))
		}
		ui.Text(label).Style(s.FontSize(12), s.FontWeight(s.Medium))
	})
}

func headerSquareIconButton(svg *ui.SVG, tip string, onClick func()) {
	ui.Row().Style(
		theme.BtnGhostStyle,
		s.Width(32),
		s.Height(32),
		s.Padding(0),
		s.Align(s.Center),
		s.Justify(s.Center),
	).Tooltip(tip).OnClick(onClick).Children(func() {
		if svg != nil {
			ui.Icon(svg).Style(s.Width(16), s.Height(16))
		}
	})
}

func viewTabButton(label string, mode state.ViewMode, app *state.AppState) {
	ui.Button(label).Style(
		s.Height(30),
		s.Radius(10),
		s.Padding(0, 12),
		s.FontSize(12),
		s.FontWeight(s.Medium),
		s.Background(func() s.Color {
			if app.ViewMode.Get() == mode {
				return theme.ColorSurface
			}
			return s.Transparent
		}),
		s.TextColor(func() s.Color {
			if app.ViewMode.Get() == mode {
				return theme.ColorTextPrimary
			}
			return theme.ColorTextMuted
		}),
	).OnClick(func() {
		app.SetViewMode(mode)
	})
}
