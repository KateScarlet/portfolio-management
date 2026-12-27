package views

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"portfolio-management/client/internal/api"
	"portfolio-management/client/internal/state"
	"portfolio-management/client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var tagColorPresets = []string{"#4F46E5", "#0EA5E9", "#10B981", "#D4AF37", "#F59E0B", "#EF4444", "#8B5CF6", "#64748B"}

// MountTagsModals attaches TagManagerModal (tag CRUD + target weights) and HoldingTagModal.
func MountTagsModals(app *state.AppState) {
	mountTagManagerModal(app)
	mountHoldingTagModal(app)
}

func mountTagManagerModal(app *state.AppState) {
	uiCtx := ui.Current()
	newName := ui.NewSignal("")
	newGroup := ui.NewSignal("")
	newColor := ui.NewSignal(tagColorPresets[0])
	editingTagID := ui.NewSignal("")
	editTagName := ui.NewSignal("")
	editTagGroup := ui.NewSignal("")
	editTagColor := ui.NewSignal(tagColorPresets[0])
	targetDrafts := ui.NewSignalFunc(map[string]string{}, nil)
	busy := ui.NewSignal(false)
	statusMsg := ui.NewSignal("")
	errMsg := ui.NewSignal("")

	ui.Watch(app.P0.ShowTagManager.Get, func(open, _ bool) {
		if !open {
			return
		}
		drafts := make(map[string]string)
		for _, t := range app.P0.TagTargets.Peek() {
			drafts[t.TagID] = fmt.Sprintf("%g", t.TargetPct)
		}
		targetDrafts.Set(drafts)
		editingTagID.Set("")
		statusMsg.Set("")
		errMsg.Set("")
	})

	createTag := func() {
		n := strings.TrimSpace(newName.Get())
		if n == "" || busy.Get() {
			errMsg.Set("请输入标签名称")
			return
		}
		busy.Set(true)
		errMsg.Set("")
		g := strings.TrimSpace(newGroup.Get())
		col := newColor.Get()
		go func() {
			_, err := app.Client.CreateTag(context.Background(), n, g, col)
			state.PostUI(uiCtx, func() {
				busy.Set(false)
				if err != nil {
					errMsg.Set(err.Error())
					return
				}
				newName.Set("")
				newGroup.Set("")
				if uiCtx != nil {
					uiCtx.Toast("标签已创建")
				}
				app.LoadTagsAndProviders(uiCtx)
			})
		}()
	}

	saveTagEdit := func() {
		tid := editingTagID.Get()
		n := strings.TrimSpace(editTagName.Get())
		if tid == "" || n == "" || busy.Get() {
			errMsg.Set("标签名称不能为空")
			return
		}
		busy.Set(true)
		errMsg.Set("")
		g := strings.TrimSpace(editTagGroup.Get())
		col := editTagColor.Get()
		go func() {
			_, err := app.Client.UpdateTag(context.Background(), tid, n, g, col)
			state.PostUI(uiCtx, func() {
				busy.Set(false)
				if err != nil {
					errMsg.Set(err.Error())
					return
				}
				editingTagID.Set("")
				if uiCtx != nil {
					uiCtx.Toast("标签已更新")
				}
				app.LoadTagsAndProviders(uiCtx)
				app.RefreshPortfolio(uiCtx)
			})
		}()
	}

	saveTargets := func() {
		p := app.CurrentPortfolio.Get()
		if p == nil || busy.Get() {
			return
		}
		drafts := targetDrafts.Get()
		var items []api.PortfolioTagTarget
		for _, tg := range app.P0.Tags.Get() {
			raw := strings.TrimSpace(drafts[tg.ID])
			if raw == "" {
				continue
			}
			v, err := strconv.ParseFloat(raw, 64)
			if err == nil && v > 0 {
				items = append(items, api.PortfolioTagTarget{TagID: tg.ID, TargetPct: v})
			}
		}
		busy.Set(true)
		errMsg.Set("")
		statusMsg.Set("")
		pid := p.ID
		go func() {
			res, err := app.Client.SavePortfolioTagTargets(context.Background(), pid, items)
			state.PostUI(uiCtx, func() {
				busy.Set(false)
				if err != nil {
					errMsg.Set(err.Error())
					return
				}
				app.P0.TagTargets.Set(res)
				statusMsg.Set("标签目标权重已保存")
				if uiCtx != nil {
					uiCtx.Toast("标签目标权重已保存")
				}
			})
		}()
	}

	ui.Dialog(app.P0.ShowTagManager, func(panel ui.Element) {
		panel.Style(theme.CardStyle, s.Width(540), s.Padding(24), s.Gap(14))

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Text("标签与目标权重管理").Style(s.FontSize(16), s.FontWeight(s.Semibold), s.TextColor(theme.ColorTextPrimary))
			ui.Button("关闭").Style(theme.BtnGhostStyle, s.Height(30)).OnClick(func() {
				editingTagID.Set("")
				app.P0.ShowTagManager.Set(false)
			})
		})

		ui.Tabs(app.P0.TagManagerTab, "标签管理", "目标权重").Style(s.Width(s.Fill))

		// Tab 0: Tag CRUD
		ui.Show(func() bool { return app.P0.TagManagerTab.Get() == 0 }, func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					ui.Dynamic(func() {
						tags := app.P0.Tags.Get()
						if len(tags) == 0 {
							ui.Text("暂无自定义标签，可在下方创建。").Style(s.FontSize(12), s.TextColor(theme.ColorTextSubtle))
							return
						}
						curEdit := editingTagID.Get()
						for _, tg := range tags {
							t := tg
							col := t.Color
							if col == "" {
								col = "#4F46E5"
							}
							if curEdit == t.ID {
								ui.Column().Style(s.Width(s.Fill), s.Radius(10), s.BorderWidth(1), s.BorderColor(theme.ColorIndigoBorder), s.Background(theme.ColorSurfaceMuted), s.Padding(8, 12), s.Gap(8)).Children(func() {
									ui.Row().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
										ui.TextInput(editTagName).Placeholder("标签名称").Style(theme.InputStyle, s.Grow(1), s.Height(32))
										ui.TextInput(editTagGroup).Placeholder("分组").Style(theme.InputStyle, s.Width(110), s.Height(32))
									})
									ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
										ui.Row().Style(s.Gap(5)).Children(func() {
											for _, hex := range tagColorPresets {
												cHex := hex
												ui.Box().Style(s.Width(18), s.Height(18), s.Radius(9), s.Background(s.Hex(cHex)), s.BorderWidth(func() float32 {
													if editTagColor.Get() == cHex {
														return 2
													}
													return 0
												}), s.BorderColor(theme.ColorTextPrimary)).OnClick(func() { editTagColor.Set(cHex) })
											}
										})
										ui.Row().Style(s.Gap(6)).Children(func() {
											ui.Button("取消").Style(theme.BtnGhostStyle, s.Height(26), s.FontSize(11)).OnClick(func() { editingTagID.Set("") })
											ui.PrimaryButton("保存").Style(theme.BtnPrimaryStyle, s.Height(26), s.FontSize(11)).Disabled(busy).OnClick(saveTagEdit)
										})
									})
								})
								continue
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
									ui.Box().Style(s.Width(10), s.Height(10), s.Radius(5), s.Background(s.Hex(col)))
									ui.Text(t.Name).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(theme.ColorTextPrimary))
									if t.GroupName != "" {
										ui.Text(t.GroupName).Style(s.FontSize(10), s.Background(theme.ColorPillBg), s.TextColor(theme.ColorTextSubtle), s.Radius(5), s.Padding(2, 6))
									}
								})
								ui.Row().Style(s.Gap(4)).Children(func() {
									ui.Button("编辑").Style(theme.BtnGhostStyle, s.Height(26), s.FontSize(11)).OnClick(func() {
										editingTagID.Set(t.ID)
										editTagName.Set(t.Name)
										editTagGroup.Set(t.GroupName)
										editTagColor.Set(col)
									})
									ui.Button("删除").Style(theme.BtnGhostStyle, s.Height(26), s.FontSize(11), s.TextColor(theme.ColorRedText)).OnClick(func() {
										tid := t.ID
										tname := t.Name
										app.AskConfirm("删除标签", "确定要删除标签「"+tname+"」吗？", "删除", true, func() {
											go func() {
												if err := app.Client.DeleteTag(context.Background(), tid); err == nil {
													app.LoadTagsAndProviders(uiCtx)
													app.RefreshPortfolio(uiCtx)
												}
											}()
										})
									})
								})
							})
						}
					})
				})

				// Create Tag Form
				ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
					ui.TextInput(newName).Placeholder("标签名称，如：美股科技").Style(theme.InputStyle, s.Grow(1))
					ui.TextInput(newGroup).Placeholder("分组（可选）").Style(theme.InputStyle, s.Width(120))
					ui.PrimaryButton("添加").Style(theme.BtnPrimaryStyle).Disabled(busy).OnClick(createTag)
				})

				// Color presets
				ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
					ui.Text("颜色：").Style(s.FontSize(11), s.TextColor(theme.ColorTextSubtle))
					for _, hex := range tagColorPresets {
						cHex := hex
						ui.Box().Style(
							s.Width(20),
							s.Height(20),
							s.Radius(10),
							s.Background(s.Hex(cHex)),
							s.BorderWidth(func() float32 {
								if newColor.Get() == cHex {
									return 2
								}
								return 0
							}),
							s.BorderColor(theme.ColorTextPrimary),
						).OnClick(func() { newColor.Set(cHex) })
					}
				})
			})
		})

		// Tab 1: Portfolio Tag Targets
		ui.Show(func() bool { return app.P0.TagManagerTab.Get() == 1 }, func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
				ui.Dynamic(func() {
					tags := app.P0.Tags.Get()
					if len(tags) == 0 {
						ui.Text("请先在「标签管理」中创建标签。").Style(s.FontSize(12), s.TextColor(theme.ColorTextSubtle))
						return
					}
					for _, tg := range tags {
						t := tg
						valSig := ui.NewSignal(targetDrafts.Peek()[t.ID])
						ui.Watch(valSig.Get, func(v, _ string) {
							cur := targetDrafts.Peek()
							next := make(map[string]string, len(cur)+1)
							for k, old := range cur {
								next[k] = old
							}
							next[t.ID] = v
							targetDrafts.Set(next)
						})

						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(10)).Children(func() {
							ui.Text(t.Name).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(theme.ColorTextPrimary))
							ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
								ui.TextInput(valSig).Placeholder("0").Style(theme.InputStyle, s.Width(90), s.Height(34))
								ui.Text("%").Style(s.FontSize(12), s.TextColor(theme.ColorTextSubtle))
							})
						})
					}
				})

				ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
					ui.PrimaryButton("保存目标权重").Style(theme.BtnPrimaryStyle).Disabled(busy).OnClick(saveTargets)
				})
			})
		})

		ui.Show(func() bool { return statusMsg.Get() != "" }, func() {
			ui.Row().Style(s.Width(s.Fill), s.Radius(10), s.Background(theme.ColorEmeraldBg), s.Padding(8, 12)).Children(func() {
				ui.Text(statusMsg).Style(s.FontSize(12), s.TextColor(theme.ColorEmeraldText))
			})
		})
		ui.Show(func() bool { return errMsg.Get() != "" }, func() {
			ui.Row().Style(theme.ErrorBannerStyle).Children(func() {
				ui.Text(errMsg).Style(s.FontSize(12), s.TextColor(theme.ColorRedText))
			})
		})
	})
}

func mountHoldingTagModal(app *state.AppState) {
	uiCtx := ui.Current()
	open := ui.NewSignal(false)
	selected := ui.NewSignalFunc(map[string]bool{}, nil)
	busy := ui.NewSignal(false)
	errMsg := ui.NewSignal("")

	ui.Watch(app.P0.TagTargetHolding.Get, func(h, _ *api.MergedHolding) {
		if h != nil {
			m := make(map[string]bool, len(h.Tags))
			for _, t := range h.Tags {
				m[t.ID] = true
			}
			selected.Set(m)
			errMsg.Set("")
			open.Set(true)
		} else {
			open.Set(false)
		}
	})
	ui.Watch(open.Get, func(isOpen, _ bool) {
		if !isOpen && app.P0.TagTargetHolding.Peek() != nil {
			app.P0.TagTargetHolding.Set(nil)
		}
	})

	save := func() {
		p := app.CurrentPortfolio.Get()
		h := app.P0.TagTargetHolding.Get()
		if p == nil || h == nil || busy.Get() {
			return
		}
		var ids []string
		for id, on := range selected.Get() {
			if on {
				ids = append(ids, id)
			}
		}
		busy.Set(true)
		errMsg.Set("")
		pid, hid := p.ID, h.ID
		go func() {
			err := app.Client.SetHoldingTags(context.Background(), pid, hid, ids)
			state.PostUI(uiCtx, func() {
				busy.Set(false)
				if err != nil {
					errMsg.Set(err.Error())
					return
				}
				app.P0.TagTargetHolding.Set(nil)
				app.LoadPortfolioData(uiCtx, pid)
			})
		}()
	}

	ui.Dialog(open, func(panel ui.Element) {
		panel.Style(theme.CardStyle, s.Width(440), s.Padding(24), s.Gap(14))
		ui.Text(func() string {
			if h := app.P0.TagTargetHolding.Get(); h != nil {
				return "设置标签 · " + h.Name
			}
			return "设置持仓标签"
		}).Style(s.FontSize(16), s.FontWeight(s.Semibold), s.TextColor(theme.ColorTextPrimary))

		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Wrap(true)).Children(func() {
			ui.Dynamic(func() {
				tags := app.P0.Tags.Get()
				if len(tags) == 0 {
					ui.Text("暂无可选标签，请先点击「管理标签」创建。").Style(s.FontSize(12), s.TextColor(theme.ColorTextSubtle))
					return
				}
				sel := selected.Get()
				for _, tg := range tags {
					t := tg
					isOn := sel[t.ID]
					ui.Button(t.Name).Style(
						s.Height(30),
						s.Radius(8),
						s.Padding(0, 12),
						s.FontSize(12),
						s.FontWeight(s.Medium),
						s.Background(func() s.Color {
							if isOn {
								return theme.ColorPrimaryBg
							}
							return theme.ColorPillBg
						}),
						s.TextColor(func() s.Color {
							if isOn {
								return theme.ColorWhite
							}
							return theme.ColorTextSecondary
						}),
					).OnClick(func() {
						cur := selected.Get()
						next := make(map[string]bool, len(cur)+1)
						for k, v := range cur {
							next[k] = v
						}
						next[t.ID] = !cur[t.ID]
						selected.Set(next)
					})
				}
			})
		})

		ui.Show(func() bool { return errMsg.Get() != "" }, func() {
			ui.Row().Style(theme.ErrorBannerStyle).Children(func() {
				ui.Text(errMsg).Style(s.FontSize(12), s.TextColor(theme.ColorRedText))
			})
		})

		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Button("管理标签").Style(theme.BtnGhostStyle).OnClick(func() {
				app.P0.TagTargetHolding.Set(nil)
				app.P0.TagManagerTab.Set(0)
				app.P0.ShowTagManager.Set(true)
			})
			ui.Row().Style(s.Gap(8)).Children(func() {
				ui.Button("取消").Style(theme.BtnGhostStyle).OnClick(func() { app.P0.TagTargetHolding.Set(nil) })
				ui.PrimaryButton("保存").Style(theme.BtnPrimaryStyle).Disabled(busy).OnClick(save)
			})
		})
	})
}
