package views

import (
	"context"
	"fmt"
	"strings"

	"portfolio-management/client/internal/api"
	"portfolio-management/client/internal/domain"
	"portfolio-management/client/internal/state"
	"portfolio-management/client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// AccountViewPanel renders the multi-account holdings view with account selector, sync trigger, and account manager modal.
func AccountViewPanel(app *state.AppState) {
	uiCtx := ui.Current()

	ui.Column().Style(s.Width(s.Fill), s.Gap(16)).Children(func() {
		// Top Account Bar
		ui.Column().Style(theme.CardStyle, s.Width(s.Fill), s.Padding(16, 20), s.Gap(12)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12), s.Wrap(true)).Children(func() {
				ui.Text("账户视图").Style(s.FontSize(16), s.FontWeight(s.Semibold), s.TextColor(theme.ColorTextPrimary))

				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Button("刷新持仓").Style(theme.BtnSecondaryStyle, s.Height(32), s.FontSize(12)).OnClick(func() {
						app.LoadAccountHoldings(uiCtx)
					})
					ui.PrimaryButton("管理账户").Style(theme.BtnPrimaryStyle, s.Height(32), s.FontSize(12)).OnClick(func() {
						app.Phase3.ShowAccountManager.Set(true)
					})
				})
			})

			// Account Filter Pills
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Wrap(true)).Children(func() {
				ui.Dynamic(func() {
					curAcc := app.CurrentAccount.Get()
					allActive := curAcc == nil
					ui.Button("全部账户").Style(
						s.Height(30),
						s.Radius(8),
						s.Padding(0, 12),
						s.FontSize(12),
						s.FontWeight(s.Medium),
						s.Background(func() s.Color {
							if allActive {
								return theme.ColorPrimaryBg
							}
							return theme.ColorPillBg
						}),
						s.TextColor(func() s.Color {
							if allActive {
								return theme.ColorWhite
							}
							return theme.ColorTextSecondary
						}),
					).OnClick(func() {
						app.CurrentAccount.Set(nil)
						app.LoadAccountHoldings(uiCtx)
					})

					for _, acc := range app.Accounts.Get() {
						a := acc
						active := curAcc != nil && curAcc.ID == a.ID
						label := a.Name
						if a.ManagementType == "api" {
							label += " (API)"
						}
						ui.Button(label).Style(
							s.Height(30),
							s.Radius(8),
							s.Padding(0, 12),
							s.FontSize(12),
							s.FontWeight(s.Medium),
							s.Background(func() s.Color {
								if active {
									return theme.ColorPrimaryBg
								}
								return theme.ColorPillBg
							}),
							s.TextColor(func() s.Color {
								if active {
									return theme.ColorWhite
								}
								return theme.ColorTextSecondary
							}),
						).OnClick(func() {
							copyA := a
							app.CurrentAccount.Set(&copyA)
							app.LoadAccountHoldings(uiCtx)
						})
					}
				})
			})
		})

		// Account Holdings Card
		ui.Column().Style(theme.CardStyle, s.Width(s.Fill), s.Padding(16, 20), s.Gap(10)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Text("账户持仓明细").Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(theme.ColorTextPrimary))
				ui.Show(func() bool {
					acc := app.CurrentAccount.Get()
					return acc != nil && acc.ManagementType == "api"
				}, func() {
					ui.Button("立即同步账户").Style(theme.BtnSecondaryStyle, s.Height(30), s.FontSize(12)).OnClick(func() {
						acc := app.CurrentAccount.Get()
						if acc == nil {
							return
						}
						aid := acc.ID
						go func() {
							_ = app.Client.TriggerAccountSync(context.Background(), aid)
							app.LoadAccountHoldings(uiCtx)
						}()
					})
				})
			})

			ui.Dynamic(func() {
				list := app.Phase3.AccountHoldings.Get()
				if len(list) == 0 {
					ui.Column().Style(s.Width(s.Fill), s.Padding(28), s.Align(s.Center)).Children(func() {
						ui.Text("当前账户暂无持仓记录").Style(s.FontSize(13), s.TextColor(theme.ColorTextSubtle))
					})
					return
				}

				for _, item := range list {
					h := item
					valD := domain.ParseDecimal(h.Value)
					costD := domain.ParseDecimal(h.Cost)
					pnlD := valD.Sub(costD)
					title := h.Name
					if title == "" {
						title = h.Symbol
					}
					ui.Row().Style(
						s.Width(s.Fill),
						s.Radius(10),
						s.BorderWidth(1),
						s.BorderColor(theme.ColorBorderLight),
						s.Padding(10, 14),
						s.Align(s.Center),
						s.Justify(s.SpaceBetween),
						s.Gap(12),
						s.Wrap(true),
					).Children(func() {
						ui.Column().Style(s.Gap(2)).Children(func() {
							ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
								ui.Text(title).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(theme.ColorTextPrimary))
								ui.Text(h.AccountName).Style(s.FontSize(10), s.Background(theme.ColorPillBg), s.TextColor(theme.ColorTextSecondary), s.Radius(5), s.Padding(2, 6))
							})
							ui.Text(fmt.Sprintf("%s · 份额 %s · 现价 %s", h.Symbol, domain.FormatShares(h.Shares), domain.FormatCurrency(h.Price, h.Currency))).Style(
								s.FontSize(11),
								s.TextColor(theme.ColorTextSubtle),
							)
						})

						ui.Column().Style(s.Align(s.End), s.Gap(2)).Children(func() {
							ui.Text(domain.FormatCurrencyDecimal(valD, h.Currency)).Style(
								s.FontSize(13),
								s.FontWeight(s.Semibold),
								s.TextColor(theme.ColorTextPrimary),
								privacyBlurAttr(app),
							)
							ui.Text(domain.FormatSignedCurrency(pnlD, h.Currency)).Style(
								s.FontSize(11),
								s.TextColor(profitColor(app, pnlD)),
								privacyBlurAttr(app),
							)
						})
					})
				}
			})
		})
	})

	mountAccountManagerModal(app)
}

func mountAccountManagerModal(app *state.AppState) {
	uiCtx := ui.Current()
	mgmtTab := ui.NewSignal(0) // 0: 手工账户, 1: API 自动同步账户
	name := ui.NewSignal("")
	broker := ui.NewSignal("")
	providerName := ui.NewSignal("")
	syncMode := ui.NewSignal("snapshot")
	syncInterval := ui.NewSignal("60")
	credDrafts := ui.NewSignalFunc(map[string]string{}, nil)
	oauthURL := ui.NewSignal("")
	oauthSessionID := ui.NewSignal("")
	oauthCallback := ui.NewSignal("")
	loading := ui.NewSignal(false)
	statusMsg := ui.NewSignal("")
	errMsg := ui.NewSignal("")

	findSelectedProvider := func() *api.AccountProvider {
		provs := app.P0.AccountProviders.Get()
		for i := range provs {
			if provs[i].DisplayName == providerName.Get() || provs[i].ID == providerName.Get() {
				return &provs[i]
			}
		}
		if len(provs) > 0 {
			return &provs[0]
		}
		return nil
	}

	ui.Watch(app.Phase3.ShowAccountManager.Get, func(open, _ bool) {
		if !open {
			return
		}
		errMsg.Set("")
		statusMsg.Set("")
		oauthURL.Set("")
		oauthCallback.Set("")
		if provs := app.P0.AccountProviders.Peek(); len(provs) > 0 && providerName.Peek() == "" {
			providerName.Set(provs[0].DisplayName)
		}
	})

	createAcc := func() {
		n := strings.TrimSpace(name.Get())
		if n == "" || loading.Get() {
			errMsg.Set("请输入账户名称")
			return
		}
		loading.Set(true)
		errMsg.Set("")
		statusMsg.Set("")

		req := api.CreateFullAccountRequest{
			Name:           n,
			Broker:         strings.TrimSpace(broker.Get()),
			ManagementType: "manual",
		}
		if mgmtTab.Get() == 1 {
			prov := findSelectedProvider()
			if prov == nil {
				loading.Set(false)
				errMsg.Set("暂无可用同步平台")
				return
			}
			targetPID := ""
			if p := app.CurrentPortfolio.Get(); p != nil {
				targetPID = p.ID
			}
			interval := 60
			if parsed, err := fmt.Sscanf(strings.TrimSpace(syncInterval.Get()), "%d", &interval); err != nil || parsed == 0 || interval < 5 {
				interval = 60
			}
			enabled := true
			req.ManagementType = "api"
			req.SyncConfig = &api.AccountSyncConfigPayload{
				Provider:            prov.ID,
				TargetPortfolioID:   targetPID,
				Credentials:         credDrafts.Get(),
				SyncMode:            syncMode.Get(),
				SyncIntervalMinutes: interval,
				Enabled:             &enabled,
			}
		}

		go func() {
			_, err := app.Client.CreateFullAccount(context.Background(), req)
			state.PostUI(uiCtx, func() {
				loading.Set(false)
				if err != nil {
					errMsg.Set(err.Error())
					return
				}
				name.Set("")
				broker.Set("")
				credDrafts.Set(map[string]string{})
				statusMsg.Set("账户创建成功")
				app.LoadWorkspace(uiCtx)
			})
		}()
	}

	ui.Dialog(app.Phase3.ShowAccountManager, func(panel ui.Element) {
		panel.Style(theme.CardStyle, s.Width(560), s.Padding(24), s.Gap(14))

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Text("账户管理").Style(s.FontSize(16), s.FontWeight(s.Semibold), s.TextColor(theme.ColorTextPrimary))
			ui.Button("关闭").Style(theme.BtnGhostStyle, s.Height(30)).OnClick(func() {
				app.Phase3.ShowAccountManager.Set(false)
			})
		})

		// Existing accounts list
		editingAccID := ui.NewSignal("")
		editAccName := ui.NewSignal("")
		editAccBroker := ui.NewSignal("")
		editSyncMode := ui.NewSignal("snapshot")
		editSyncInterval := ui.NewSignal("60")
		editSyncEnabled := ui.NewSignal(true)
		editTargetPortfolio := ui.NewSignal("")
		editAccHoldings := ui.NewSignalFunc([]api.Holding(nil), nil)
		editTesting := ui.NewSignal(false)

		loadEditAccountHoldings := func(aid string) {
			go func() {
				if list, err := app.Client.FetchAccountHoldings(context.Background(), aid, true); err == nil {
					state.PostUI(uiCtx, func() { editAccHoldings.Set(list) })
				}
			}()
		}

		ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			ui.Dynamic(func() {
				curEdit := editingAccID.Get()
				for _, acc := range app.Accounts.Get() {
					a := acc
					if curEdit == a.ID {
						ui.Column().Style(s.Width(s.Fill), s.Radius(10), s.BorderWidth(1), s.BorderColor(theme.ColorIndigoBorder), s.Background(theme.ColorSurfaceMuted), s.Padding(10, 12), s.Gap(8)).Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
								ui.TextInput(editAccName).Placeholder("账户名称").Style(theme.InputStyle, s.Grow(1), s.Height(32))
								ui.TextInput(editAccBroker).Placeholder("券商").Style(theme.InputStyle, s.Width(120), s.Height(32))
								ui.PrimaryButton("保存").Style(theme.BtnPrimaryStyle, s.Height(30), s.FontSize(11)).OnClick(func() {
									aid := a.ID
									n := strings.TrimSpace(editAccName.Get())
									b := strings.TrimSpace(editAccBroker.Get())
									if n == "" {
										return
									}
									payload := map[string]any{"name": n, "broker": b}
									if a.ManagementType == "api" {
										interval := 60
										_, _ = fmt.Sscanf(strings.TrimSpace(editSyncInterval.Get()), "%d", &interval)
										if interval <= 0 {
											interval = 60
										}
										en := editSyncEnabled.Get()
										targetPID := ""
										for _, pf := range app.Portfolios.Peek() {
											if pf.Name == editTargetPortfolio.Get() {
												targetPID = pf.ID
												break
											}
										}
										syncCfg := map[string]any{
											"syncMode":            editSyncMode.Get(),
											"syncIntervalMinutes": interval,
											"enabled":             en,
										}
										if targetPID != "" {
											syncCfg["targetPortfolioId"] = targetPID
										}
										payload["syncConfig"] = syncCfg
									}
									go func() {
										if _, err := app.Client.UpdateAccount(context.Background(), aid, payload); err == nil {
											state.PostUI(uiCtx, func() {
												editingAccID.Set("")
												if uiCtx != nil {
													uiCtx.Toast("账户信息已更新")
												}
											})
											app.LoadWorkspace(uiCtx)
										}
									}()
								})
								ui.Button("取消").Style(theme.BtnGhostStyle, s.Height(30), s.FontSize(11)).OnClick(func() { editingAccID.Set("") })
							})

							if a.ManagementType == "api" {
								ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
									ui.Select(editSyncMode, []string{"snapshot", "incremental"}).Style(s.Width(116), s.Height(30))
									ui.TextInput(editSyncInterval).Placeholder("间隔(分)").Style(theme.InputStyle, s.Width(76), s.Height(30))
									ui.Checkbox(editSyncEnabled, "启用自动同步")
									if pfs := app.Portfolios.Get(); len(pfs) > 0 {
										names := make([]string, len(pfs))
										for i, pf := range pfs {
											names[i] = pf.Name
										}
										ui.Select(editTargetPortfolio, names).Style(s.Width(130), s.Height(30))
									}
									ui.Button("测试连接").Style(theme.BtnSecondaryStyle, s.Height(28), s.FontSize(11)).Disabled(editTesting).OnClick(func() {
										editTesting.Set(true)
										aid := a.ID
										go func() {
											res, err := app.Client.TestAccountSync(context.Background(), aid)
											state.PostUI(uiCtx, func() {
												editTesting.Set(false)
												if err != nil {
													errMsg.Set(err.Error())
												} else if !res.Success {
													errMsg.Set(res.Message)
												} else {
													statusMsg.Set("连接测试通过：" + res.Message)
													if uiCtx != nil {
														uiCtx.Toast("账户连接测试通过")
													}
												}
											})
										}()
									})
								})

								// Hidden / Visible holdings management for API account
								ui.Dynamic(func() {
									hs := editAccHoldings.Get()
									if len(hs) == 0 {
										return
									}
									hiddenCount := 0
									for _, h := range hs {
										if h.Hidden {
											hiddenCount++
										}
									}
									ui.Column().Style(s.Width(s.Fill), s.Gap(4), s.Padding(6, 0, 0, 0), s.BorderWidth(1, 0, 0, 0), s.BorderColor(theme.ColorBorderLight)).Children(func() {
										ui.Text(fmt.Sprintf("账户持仓显示管理（共 %d 项，已隐藏 %d 项）", len(hs), hiddenCount)).Style(s.FontSize(11), s.FontWeight(s.Medium), s.TextColor(theme.ColorTextMuted))
										limit := min(len(hs), 8)
										for _, item := range hs[:limit] {
											hi := item
											lbl := hi.Name
											if lbl == "" {
												lbl = hi.Symbol
											}
											ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
												statusTxt := "显示中"
												btnTxt := "隐藏"
												if hi.Hidden {
													statusTxt = "已隐藏"
													btnTxt = "恢复显示"
												}
												ui.Text(fmt.Sprintf("%s (%s) · %s", lbl, hi.Symbol, statusTxt)).Style(s.FontSize(11), s.TextColor(theme.ColorTextSecondary))
												ui.Button(btnTxt).Style(theme.BtnGhostStyle, s.Height(24), s.FontSize(10)).OnClick(func() {
													pid := hi.PortfolioID
													if pid == "" {
														if cur := app.CurrentPortfolio.Peek(); cur != nil {
															pid = cur.ID
														}
													}
													hid, nextHidden, aid := hi.ID, !hi.Hidden, a.ID
													go func() {
														if _, err := app.Client.UpdateHolding(context.Background(), pid, hid, map[string]any{"hidden": nextHidden}); err == nil {
															loadEditAccountHoldings(aid)
															if cur := app.CurrentPortfolio.Peek(); cur != nil {
																app.LoadPortfolioData(uiCtx, cur.ID)
															}
														}
													}()
												})
											})
										}
									})
								})
							}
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
						s.Gap(8),
					).Children(func() {
						ui.Column().Style(s.Gap(2)).Children(func() {
							ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
								ui.Text(a.Name).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(theme.ColorTextPrimary))
								if a.ManagementType == "api" {
									ui.Text("API 同步").Style(s.FontSize(10), s.Background(theme.ColorIndigoBg), s.TextColor(theme.ColorIndigoText), s.Radius(5), s.Padding(2, 6))
								}
							})
							if a.Broker != "" {
								ui.Text(a.Broker).Style(s.FontSize(11), s.TextColor(theme.ColorTextSubtle))
							}
						})

						ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
							ui.Button("编辑").Style(theme.BtnGhostStyle, s.Height(26), s.FontSize(11)).OnClick(func() {
								editingAccID.Set(a.ID)
								editAccName.Set(a.Name)
								editAccBroker.Set(a.Broker)
								editAccHoldings.Set(nil)
								if a.SyncConfig != nil {
									if a.SyncConfig.SyncMode != "" {
										editSyncMode.Set(a.SyncConfig.SyncMode)
									}
									if a.SyncConfig.SyncIntervalMinutes > 0 {
										editSyncInterval.Set(fmt.Sprintf("%d", a.SyncConfig.SyncIntervalMinutes))
									}
									editSyncEnabled.Set(a.SyncConfig.Enabled)
									for _, pf := range app.Portfolios.Peek() {
										if pf.ID == a.SyncConfig.TargetPortfolioID {
											editTargetPortfolio.Set(pf.Name)
											break
										}
									}
								}
								if a.ManagementType == "api" {
									loadEditAccountHoldings(a.ID)
								}
							})
							if a.ManagementType == "api" {
								ui.Button("转为手工").Style(theme.BtnGhostStyle, s.Height(26), s.FontSize(11)).OnClick(func() {
									aid, aname := a.ID, a.Name
									app.AskConfirm("转为手工账户", "确定将「"+aname+"」转为手工管理并清除同步凭据吗？", "确认转换", false, func() {
										go func() {
											if _, err := app.Client.ConvertAccountToManual(context.Background(), aid); err == nil {
												app.LoadWorkspace(uiCtx)
											}
										}()
									})
								})
							}
							if !a.IsDefault {
								ui.Button("删除").Style(theme.BtnGhostStyle, s.Height(26), s.FontSize(11), s.TextColor(theme.ColorRedText)).OnClick(func() {
									aid, aname := a.ID, a.Name
									app.AskConfirm("删除账户", "确定要删除账户「"+aname+"」吗？", "删除", true, func() {
										go func() {
											if err := app.Client.DeleteAccount(context.Background(), aid); err == nil {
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

		// New Account Tabs: Manual vs API Sync
		ui.Tabs(mgmtTab, "新建手工账户", "新建 API 同步账户").Style(s.Width(s.Fill))

		ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			ui.TextInput(name).Placeholder("账户名称").Style(theme.InputStyle, s.Grow(1))
			ui.TextInput(broker).Placeholder("券商/平台（可选）").Style(theme.InputStyle, s.Width(160))
		})

		// API Sync Fields
		ui.Show(func() bool { return mgmtTab.Get() == 1 }, func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
					ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
						ui.Text("同步平台").Style(theme.LabelStyle)
						ui.Select(providerName, func() []string {
							provs := app.P0.AccountProviders.Get()
							out := make([]string, len(provs))
							for i, pr := range provs {
								out[i] = pr.DisplayName
							}
							return out
						}).Style(s.Width(s.Fill), s.Height(36))
					})
					ui.Column().Style(s.Width(120), s.Gap(4)).Children(func() {
						ui.Text("同步模式").Style(theme.LabelStyle)
						ui.Select(syncMode, []string{"snapshot", "transactions"}).Style(s.Width(s.Fill), s.Height(36))
					})
					ui.Column().Style(s.Width(96), s.Gap(4)).Children(func() {
						ui.Text("间隔(分)").Style(theme.LabelStyle)
						ui.TextInput(syncInterval).Style(theme.InputStyle, s.Height(36))
					})
				})

				// Dynamic Credential Fields for selected provider
				ui.Dynamic(func() {
					prov := findSelectedProvider()
					if prov == nil {
						return
					}
					for _, field := range prov.CredentialFields {
						f := field
						valSig := ui.NewSignal(credDrafts.Peek()[f.Key])
						ui.Watch(valSig.Get, func(v, _ string) {
							cur := credDrafts.Peek()
							next := make(map[string]string, len(cur)+1)
							for k, old := range cur {
								next[k] = old
							}
							next[f.Key] = v
							credDrafts.Set(next)
						})
						ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
							ui.Text(f.Label).Style(theme.LabelStyle)
							ui.TextInput(valSig).Placeholder(f.Placeholder).Password(f.Secret).Style(theme.InputStyle, s.Height(34))
						})
					}

					// Test Credentials & OAuth Actions
					ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Wrap(true)).Children(func() {
						ui.Button("测试连接").Style(theme.BtnSecondaryStyle, s.Height(32), s.FontSize(12)).Disabled(loading).OnClick(func() {
							loading.Set(true)
							errMsg.Set("")
							statusMsg.Set("")
							pid := prov.ID
							creds := credDrafts.Get()
							go func() {
								res, err := app.Client.TestProviderCredentials(context.Background(), pid, creds)
								state.PostUI(uiCtx, func() {
									loading.Set(false)
									if err != nil {
										errMsg.Set(err.Error())
									} else if !res.Success {
										errMsg.Set(res.Message)
									} else {
										statusMsg.Set("连接测试通过：" + res.Message)
									}
								})
							}()
						})

						if prov.SupportsOAuth {
							ui.Button("获取 OAuth 授权链接").Style(theme.BtnSecondaryStyle, s.Height(32), s.FontSize(12)).Disabled(loading).OnClick(func() {
								loading.Set(true)
								errMsg.Set("")
								pid := prov.ID
								creds := credDrafts.Get()
								go func() {
									res, err := app.Client.BuildProviderOAuthURL(context.Background(), pid, "", creds)
									state.PostUI(uiCtx, func() {
										loading.Set(false)
										if err != nil {
											errMsg.Set(err.Error())
											return
										}
										oauthURL.Set(res.AuthURL)
										oauthSessionID.Set(res.SessionID)
										statusMsg.Set("已生成授权链接，完成授权后请粘贴回调 URL")
									})
								}()
							})
						}
					})
				})

				ui.Show(func() bool { return oauthURL.Get() != "" }, func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
						ui.Text(oauthURL).Style(s.FontSize(11), s.TextColor(theme.ColorIndigoText))
						ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
							ui.TextInput(oauthCallback).Placeholder("粘贴授权后的回调 URL").Style(theme.InputStyle, s.Grow(1), s.Height(34))
							ui.Button("交换令牌").Style(theme.BtnSecondaryStyle, s.Height(34), s.FontSize(12)).OnClick(func() {
								prov := findSelectedProvider()
								if prov == nil {
									return
								}
								loading.Set(true)
								pid, cb, sid, creds := prov.ID, oauthCallback.Get(), oauthSessionID.Get(), credDrafts.Get()
								go func() {
									res, err := app.Client.ExchangeProviderOAuthCode(context.Background(), pid, "", cb, sid, creds)
									state.PostUI(uiCtx, func() {
										loading.Set(false)
										if err != nil {
											errMsg.Set(err.Error())
											return
										}
										if len(res.Credentials) > 0 {
											credDrafts.Set(res.Credentials)
										}
										statusMsg.Set("OAuth 授权成功：" + res.Message)
									})
								}()
							})
						})
					})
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

		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).Children(func() {
			ui.PrimaryButton("创建账户").Style(theme.BtnPrimaryStyle).Disabled(loading).OnClick(createAcc)
		})
	})
}
