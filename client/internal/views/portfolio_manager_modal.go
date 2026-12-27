package views

import (
	"context"
	"strings"

	"portfolio-management/client/internal/state"
	"portfolio-management/client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// MountPortfolioManagerModal attaches the portfolio CRUD dialog matching web/src/components/PortfolioManager.tsx.
func MountPortfolioManagerModal(app *state.AppState) {
	uiCtx := ui.Current()
	newName := ui.NewSignal("")
	newDesc := ui.NewSignal("")
	editingID := ui.NewSignal("")
	editName := ui.NewSignal("")
	editDesc := ui.NewSignal("")
	busy := ui.NewSignal(false)
	errMsg := ui.NewSignal("")

	createPortfolio := func() {
		n := strings.TrimSpace(newName.Get())
		if n == "" || busy.Get() {
			errMsg.Set("请输入投资组合名称")
			return
		}
		busy.Set(true)
		errMsg.Set("")
		d := strings.TrimSpace(newDesc.Get())
		go func() {
			_, err := app.Client.CreatePortfolio(context.Background(), n, d)
			state.PostUI(uiCtx, func() {
				busy.Set(false)
				if err != nil {
					errMsg.Set(err.Error())
					return
				}
				newName.Set("")
				newDesc.Set("")
				app.LoadWorkspace(uiCtx)
			})
		}()
	}

	saveEdit := func() {
		id := editingID.Get()
		n := strings.TrimSpace(editName.Get())
		if id == "" || n == "" || busy.Get() {
			errMsg.Set("组合名称不能为空")
			return
		}
		busy.Set(true)
		errMsg.Set("")
		d := strings.TrimSpace(editDesc.Get())
		go func() {
			_, err := app.Client.UpdatePortfolio(context.Background(), id, n, d)
			state.PostUI(uiCtx, func() {
				busy.Set(false)
				if err != nil {
					errMsg.Set(err.Error())
					return
				}
				editingID.Set("")
				app.LoadWorkspace(uiCtx)
			})
		}()
	}

	ui.Dialog(app.P0.ShowPortfolioManager, func(panel ui.Element) {
		panel.Style(theme.CardStyle, s.Width(520), s.Padding(24), s.Gap(14))

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Text("投资组合管理").Style(s.FontSize(16), s.FontWeight(s.Semibold), s.TextColor(theme.ColorTextPrimary))
			ui.Button("关闭").Style(theme.BtnGhostStyle, s.Height(30)).OnClick(func() {
				editingID.Set("")
				app.P0.ShowPortfolioManager.Set(false)
			})
		})

		// Existing Portfolios
		ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			ui.Dynamic(func() {
				curEdit := editingID.Get()
				for _, pf := range app.Portfolios.Get() {
					p := pf
					if curEdit == p.ID {
						ui.Column().Style(
							s.Width(s.Fill),
							s.Radius(10),
							s.BorderWidth(1),
							s.BorderColor(theme.ColorIndigoBorder),
							s.Background(theme.ColorSurfaceMuted),
							s.Padding(10, 12),
							s.Gap(8),
						).Children(func() {
							ui.TextInput(editName).Placeholder("组合名称").Style(theme.InputStyle, s.Height(34))
							ui.TextInput(editDesc).Placeholder("描述（可选）").Style(theme.InputStyle, s.Height(34))
							ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(6)).Children(func() {
								ui.Button("取消").Style(theme.BtnGhostStyle, s.Height(28)).OnClick(func() { editingID.Set("") })
								ui.PrimaryButton("保存").Style(theme.BtnPrimaryStyle, s.Height(28), s.FontSize(12)).Disabled(busy).OnClick(saveEdit)
							})
						})
						continue
					}

					ui.Row().Style(
						s.Width(s.Fill),
						s.Radius(10),
						s.BorderWidth(1),
						s.BorderColor(theme.ColorBorderLight),
						s.Padding(10, 12),
						s.Align(s.Center),
						s.Justify(s.SpaceBetween),
						s.Gap(8),
					).Children(func() {
						ui.Column().Style(s.Gap(2)).Children(func() {
							ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
								ui.Text(p.Name).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(theme.ColorTextPrimary))
								if p.IsDefault {
									ui.Text("默认").Style(s.FontSize(10), s.Background(theme.ColorPillBg), s.TextColor(theme.ColorTextMuted), s.Radius(5), s.Padding(2, 6))
								}
							})
							if p.Description != "" {
								ui.Text(p.Description).Style(s.FontSize(11), s.TextColor(theme.ColorTextSubtle))
							}
						})

						ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
							ui.Button("编辑").Style(theme.BtnGhostStyle, s.Height(26), s.FontSize(11)).OnClick(func() {
								editingID.Set(p.ID)
								editName.Set(p.Name)
								editDesc.Set(p.Description)
							})
							if !p.IsDefault {
								ui.Button("删除").Style(theme.BtnGhostStyle, s.Height(26), s.FontSize(11), s.TextColor(theme.ColorRedText)).OnClick(func() {
									pid := p.ID
									pname := p.Name
									app.AskConfirm("删除投资组合", "确定要删除投资组合「"+pname+"」吗？该操作不可恢复。", "删除", true, func() {
										go func() {
											if err := app.Client.DeletePortfolio(context.Background(), pid); err == nil {
												app.LoadWorkspace(uiCtx)
											}
										}()
									})
								})
							}
						})
					})
				}
			})
		})

		// Create new portfolio
		ui.Column().Style(
			s.Width(s.Fill),
			s.Padding(12, 0, 0, 0),
			s.BorderWidth(1, 0, 0, 0),
			s.BorderColor(theme.ColorBorderLight),
			s.Gap(8),
		).Children(func() {
			ui.Text("新建投资组合").Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(theme.ColorTextPrimary))
			ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				ui.TextInput(newName).Placeholder("组合名称，如：美股长期").Style(theme.InputStyle, s.Grow(1))
				ui.TextInput(newDesc).Placeholder("描述（可选）").Style(theme.InputStyle, s.Width(160))
				ui.PrimaryButton("创建").Style(theme.BtnPrimaryStyle).Disabled(busy).OnClick(createPortfolio)
			})
		})

		ui.Show(func() bool { return errMsg.Get() != "" }, func() {
			ui.Row().Style(theme.ErrorBannerStyle).Children(func() {
				ui.Text(errMsg).Style(s.FontSize(12), s.TextColor(theme.ColorRedText))
			})
		})
	})
}
