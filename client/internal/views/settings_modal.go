package views

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"portfolio-management/client/internal/api"
	"portfolio-management/client/internal/platform"
	"portfolio-management/client/internal/state"
	"portfolio-management/client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	snapshotFreqOptions = []string{"off", "daily", "weekly", "monthly"}
	csvExportOptions    = []string{"holdings", "lots", "transactions", "dividends", "records"}
	restoreModeOptions  = []string{"merge", "replace"}
)

// MountSettingsModal attaches the complete 6-tab SettingsPanel dialog matching web/src/components/settings/*.
func MountSettingsModal(app *state.AppState) {
	uiCtx := ui.Current()
	activeTab := ui.NewSignal(0) // 0:投资与展示 1:自动快照 2:行情数据源 3:通知推送 4:安全与Passkey 5:数据与备份

	// Tab 0: Invest & Display
	displayCur := ui.NewSignal("CNY")
	colorScheme := ui.NewSignal("绿涨红跌")
	driftThreshold := ui.NewSignal("5")
	syncInterval := ui.NewSignal("30")
	tStocks := ui.NewSignal("25")
	tBonds := ui.NewSignal("25")
	tCash := ui.NewSignal("25")
	tCommodities := ui.NewSignal("25")
	tCrypto := ui.NewSignal("0")
	tRealEstate := ui.NewSignal("0")
	tOther := ui.NewSignal("0")

	// Tab 1: Auto Snapshot
	snapFreq := ui.NewSignal("off")
	snapTime := ui.NewSignal("21:00")
	snapTZ := ui.NewSignal("Asia/Shanghai")
	snapSyncBefore := ui.NewSignal(true)
	snapStatus := ui.NewSignal[*api.SnapshotStatus](nil)

	// Tab 2: Market Sources
	marketCfg := ui.NewSignalFunc(map[string][]string{}, nil)
	sourceNames := ui.NewSignalFunc(map[string]string{}, nil)
	sourceTestRes := ui.NewSignalFunc(map[string]api.SourceTestResult{}, nil)

	// Tab 3: Notifications (Telegram & Bark)
	tgEnabled := ui.NewSignal(false)
	tgToken := ui.NewSignal("")
	tgChatID := ui.NewSignal("")
	tgPriceThreshold := ui.NewSignal("5")
	barkEnabled := ui.NewSignal(false)
	barkKey := ui.NewSignal("")
	barkURL := ui.NewSignal("https://api.day.app")

	// Tab 4: Passkey & Admin Security (OIDC / WebAuthn)
	passkeyName := ui.NewSignal("")
	passkeys := ui.NewSignalFunc[[]api.WebAuthnCredentialInfo](nil, nil)
	oidcEnabled := ui.NewSignal(false)
	oidcIssuer := ui.NewSignal("")
	oidcClientID := ui.NewSignal("")
	oidcSecret := ui.NewSignal("")
	oidcRedirect := ui.NewSignal("")
	waEnabled := ui.NewSignal(false)
	waRPID := ui.NewSignal("")
	waOrigins := ui.NewSignal("")

	// Tab 5: Data & Backup
	csvType := ui.NewSignal("holdings")
	backupIncludeSecrets := ui.NewSignal(false)
	restoreMode := ui.NewSignal("merge")

	busy := ui.NewSignal(false)
	statusMsg := ui.NewSignal("")
	errMsg := ui.NewSignal("")

	loadExtendedSettings := func() {
		p := app.CurrentPortfolio.Peek()
		u := app.User.Peek()
		go func() {
			ctx := context.Background()
			if p != nil {
				if raw, err := app.Client.FetchRawPortfolioSettings(ctx, p.ID); err == nil {
					state.PostUI(uiCtx, func() {
						if v := raw["snapshot_frequency"]; v != "" {
							snapFreq.Set(v)
						}
						if v := raw["snapshot_time"]; v != "" {
							snapTime.Set(v)
						}
						if v := raw["snapshot_timezone"]; v != "" {
							snapTZ.Set(v)
						}
						snapSyncBefore.Set(raw["snapshot_sync_before"] != "false")
						tgEnabled.Set(raw["telegram_enabled"] == "true")
						tgToken.Set(raw["telegram_bot_token"])
						tgChatID.Set(raw["telegram_chat_id"])
						if v := raw["telegram_price_threshold"]; v != "" {
							tgPriceThreshold.Set(v)
						}
						barkEnabled.Set(raw["bark_enabled"] == "true")
						barkKey.Set(raw["bark_device_key"])
						if v := raw["bark_server_url"]; v != "" {
							barkURL.Set(v)
						}
					})
				}
				if st, err := app.Client.FetchSnapshotStatus(ctx, p.ID); err == nil {
					cp := st
					state.PostUI(uiCtx, func() { snapStatus.Set(&cp) })
				}
			}
			if ms, err := app.Client.FetchMarketSources(ctx); err == nil {
				cfg := ms.Config
				if len(cfg) == 0 {
					cfg = ms.Available
				}
				state.PostUI(uiCtx, func() {
					marketCfg.Set(cfg)
					sourceNames.Set(ms.SourceNames)
				})
			}
			if creds, err := app.Client.ListWebAuthnCredentials(ctx); err == nil {
				state.PostUI(uiCtx, func() { passkeys.Set(creds) })
			}
			if u != nil && u.Role == "admin" {
				if oc, err := app.Client.FetchOIDCConfig(ctx); err == nil {
					state.PostUI(uiCtx, func() {
						oidcEnabled.Set(oc.Enabled)
						oidcIssuer.Set(oc.Issuer)
						oidcClientID.Set(oc.ClientID)
						oidcRedirect.Set(oc.RedirectURL)
					})
				}
				if wc, err := app.Client.FetchWebAuthnConfig(ctx); err == nil {
					state.PostUI(uiCtx, func() {
						waEnabled.Set(wc.Enabled)
						waRPID.Set(wc.RPID)
						waOrigins.Set(strings.Join(wc.RPOrigins, ","))
					})
				}
			}
		}()
	}

	ui.Watch(app.Phase3.ShowSettingsModal.Get, func(open, _ bool) {
		if !open {
			return
		}
		cfg := app.Settings.Peek()
		displayCur.Set(cfg.DisplayCurrency)
		if cfg.ColorScheme == "red-up" {
			colorScheme.Set("红涨绿跌")
		} else {
			colorScheme.Set("绿涨红跌")
		}
		driftThreshold.Set(fmt.Sprintf("%g", cfg.DriftThreshold))
		syncInterval.Set(strconv.Itoa(cfg.SyncInterval))
		tStocks.Set(fmt.Sprintf("%g", cfg.TargetPcts[api.AssetStocks]))
		tBonds.Set(fmt.Sprintf("%g", cfg.TargetPcts[api.AssetBonds]))
		tCash.Set(fmt.Sprintf("%g", cfg.TargetPcts[api.AssetCash]))
		tCommodities.Set(fmt.Sprintf("%g", cfg.TargetPcts[api.AssetCommodities]))
		tCrypto.Set(fmt.Sprintf("%g", cfg.TargetPcts[api.AssetCrypto]))
		tRealEstate.Set(fmt.Sprintf("%g", cfg.TargetPcts[api.AssetRealEstate]))
		tOther.Set(fmt.Sprintf("%g", cfg.TargetPcts[api.AssetOther]))
		statusMsg.Set("")
		errMsg.Set("")
		loadExtendedSettings()
	})

	savePortfolioMap := func(payload map[string]string, okText string) {
		p := app.CurrentPortfolio.Get()
		if p == nil || busy.Get() {
			return
		}
		busy.Set(true)
		errMsg.Set("")
		statusMsg.Set("")
		pid := p.ID
		go func() {
			err := app.Client.UpdatePortfolioSettings(context.Background(), pid, payload)
			state.PostUI(uiCtx, func() {
				busy.Set(false)
				if err != nil {
					errMsg.Set(err.Error())
					return
				}
				statusMsg.Set(okText)
				app.LoadPortfolioData(uiCtx, pid)
			})
		}()
	}

	ui.Dialog(app.Phase3.ShowSettingsModal, func(panel ui.Element) {
		panel.Style(theme.CardStyle, s.Width(660), s.Padding(24), s.Gap(14))

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Text("系统与组合设置").Style(s.FontSize(17), s.FontWeight(s.Semibold), s.TextColor(theme.ColorTextPrimary))
			ui.Button("关闭").Style(theme.BtnGhostStyle, s.Height(30)).OnClick(func() {
				app.Phase3.ShowSettingsModal.Set(false)
			})
		})

		ui.Tabs(activeTab, "投资与展示", "自动快照", "行情数据源", "通知推送", "安全与 Passkey", "数据与备份").Style(s.Width(s.Fill))

		// Tab 0: Invest & Display
		ui.Show(func() bool { return activeTab.Get() == 0 }, func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
					ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
						ui.Text("显示币种").Style(theme.LabelStyle)
						ui.Select(displayCur, currencyOptions).Style(s.Width(s.Fill), s.Height(36))
					})
					ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
						ui.Text("涨跌配色").Style(theme.LabelStyle)
						ui.Select(colorScheme, []string{"绿涨红跌", "红涨绿跌"}).Style(s.Width(s.Fill), s.Height(36))
					})
				})

				ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
					ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
						ui.Text("偏离预警阈值 (%)").Style(theme.LabelStyle)
						ui.TextInput(driftThreshold).Style(theme.InputStyle, s.Height(36))
					})
					ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
						ui.Text("自动同步间隔 (分钟，0=关闭)").Style(theme.LabelStyle)
						ui.TextInput(syncInterval).Style(theme.InputStyle, s.Height(36))
					})
				})

				ui.Text("目标资产配置比例 (%)").Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(theme.ColorTextPrimary))
				ui.Box().Style(s.Width(s.Fill), s.Columns(s.Repeat(4, s.Fr(1))), s.Gap(8)).Children(func() {
					targetField("股票", tStocks)
					targetField("债券", tBonds)
					targetField("现金", tCash)
					targetField("大宗商品", tCommodities)
					targetField("加密货币", tCrypto)
					targetField("房地产", tRealEstate)
					targetField("其他", tOther)
				})

				ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
					ui.PrimaryButton("保存投资设置").Style(theme.BtnPrimaryStyle).Disabled(busy).OnClick(func() {
						cs := "green-up"
						if colorScheme.Get() == "红涨绿跌" {
							cs = "red-up"
						}
						savePortfolioMap(map[string]string{
							"display_currency":   displayCur.Get(),
							"color_scheme":       cs,
							"drift_threshold":    strings.TrimSpace(driftThreshold.Get()),
							"sync_interval":      strings.TrimSpace(syncInterval.Get()),
							"target_stocks":      strings.TrimSpace(tStocks.Get()),
							"target_bonds":       strings.TrimSpace(tBonds.Get()),
							"target_cash":        strings.TrimSpace(tCash.Get()),
							"target_commodities": strings.TrimSpace(tCommodities.Get()),
							"target_crypto":      strings.TrimSpace(tCrypto.Get()),
							"target_real_estate": strings.TrimSpace(tRealEstate.Get()),
							"target_other":       strings.TrimSpace(tOther.Get()),
						}, "投资与展示设置已保存")
					})
				})
			})
		})

		// Tab 1: Auto Snapshot Schedule
		ui.Show(func() bool { return activeTab.Get() == 1 }, func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
					ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
						ui.Text("快照频率").Style(theme.LabelStyle)
						ui.Select(snapFreq, snapshotFreqOptions).Style(s.Width(s.Fill), s.Height(36))
					})
					ui.Column().Style(s.Width(120), s.Gap(4)).Children(func() {
						ui.Text("执行时间 (HH:MM)").Style(theme.LabelStyle)
						ui.TextInput(snapTime).Placeholder("21:00").Style(theme.InputStyle, s.Height(36))
					})
					ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
						ui.Text("时区 (IANA)").Style(theme.LabelStyle)
						ui.TextInput(snapTZ).Placeholder("Asia/Shanghai").Style(theme.InputStyle, s.Height(36))
					})
				})

				ui.Checkbox(snapSyncBefore, "快照前先自动同步最新行情")

				ui.Dynamic(func() {
					if st := snapStatus.Get(); st != nil {
						ui.Column().Style(s.Width(s.Fill), s.Radius(10), s.Background(theme.ColorSurfaceMuted), s.Padding(10, 12), s.Gap(4)).Children(func() {
							ui.Text(fmt.Sprintf("状态：启用=%v · 下次执行=%s · 上次执行=%s", st.Enabled, st.NextRunAt, st.LastRunAt)).Style(s.FontSize(11), s.TextColor(theme.ColorTextSecondary))
							if st.LastError != "" {
								ui.Text("上次错误：" + st.LastError).Style(s.FontSize(11), s.TextColor(theme.ColorRedText))
							}
						})
					}
				})

				ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
					ui.PrimaryButton("保存快照计划").Style(theme.BtnPrimaryStyle).Disabled(busy).OnClick(func() {
						savePortfolioMap(map[string]string{
							"snapshot_frequency":   snapFreq.Get(),
							"snapshot_time":        strings.TrimSpace(snapTime.Get()),
							"snapshot_timezone":    strings.TrimSpace(snapTZ.Get()),
							"snapshot_sync_before": strconv.FormatBool(snapSyncBefore.Get()),
						}, "自动快照计划已保存")
					})
				})
			})
		})

		// Tab 2: Market Sources Priority & Testing
		ui.Show(func() bool { return activeTab.Get() == 2 }, func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
				ui.Dynamic(func() {
					cfg := marketCfg.Get()
					names := sourceNames.Get()
					resMap := sourceTestRes.Get()
					if len(cfg) == 0 {
						ui.Text("正在加载行情数据源配置...").Style(s.FontSize(12), s.TextColor(theme.ColorTextSubtle))
						return
					}
					markets := make([]string, 0, len(cfg))
					for m := range cfg {
						markets = append(markets, m)
					}
					sort.Strings(markets)

					for _, mkt := range markets {
						m := mkt
						srcs := cfg[m]
						ui.Row().Style(
							s.Width(s.Fill),
							s.Radius(10),
							s.BorderWidth(1),
							s.BorderColor(theme.ColorBorderLight),
							s.Padding(8, 12),
							s.Align(s.Center),
							s.Justify(s.SpaceBetween),
							s.Gap(8),
							s.Wrap(true),
						).Children(func() {
							ui.Text(m).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(theme.ColorTextPrimary), s.MinWidth(90))
							ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
								for idx, src := range srcs {
									i, sid := idx, src
									lbl := sid
									if dn := names[sid]; dn != "" {
										lbl = dn
									}
									if r, ok := resMap[m+":"+sid]; ok {
										if r.Success {
											lbl += fmt.Sprintf(" (%dms)", r.Latency)
										} else {
											lbl += " (失败)"
										}
									}
									ui.Button(fmt.Sprintf("%d.%s", i+1, lbl)).Style(theme.BtnGhostStyle, s.Height(26), s.FontSize(11), s.Background(theme.ColorPillBg)).OnClick(func() {
										// Rotate clicked source to top priority
										if i == 0 {
											return
										}
										nextCfg := make(map[string][]string, len(cfg))
										for k, v := range cfg {
											cp := append([]string(nil), v...)
											nextCfg[k] = cp
										}
										list := nextCfg[m]
										picked := list[i]
										list = append([]string{picked}, append(list[:i], list[i+1:]...)...)
										nextCfg[m] = list
										marketCfg.Set(nextCfg)
									})
								}
							})
						})
					}
				})

				ui.Text("提示：点击任意数据源可将其置顶为最高优先级。").Style(s.FontSize(11), s.TextColor(theme.ColorTextHint))

				ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).Children(func() {
					ui.Button("测速全部数据源").Style(theme.BtnSecondaryStyle).Disabled(busy).OnClick(func() {
						busy.Set(true)
						errMsg.Set("")
						statusMsg.Set("")
						cfg := marketCfg.Get()
						go func() {
							res, err := app.Client.TestMarketSources(context.Background(), cfg)
							state.PostUI(uiCtx, func() {
								busy.Set(false)
								if err != nil {
									errMsg.Set(err.Error())
									return
								}
								sourceTestRes.Set(res.Results)
								statusMsg.Set(fmt.Sprintf("测速完成（共 %d 项）", len(res.Results)))
							})
						}()
					})
					ui.PrimaryButton("保存数据源顺序").Style(theme.BtnPrimaryStyle).Disabled(busy).OnClick(func() {
						busy.Set(true)
						errMsg.Set("")
						cfg := marketCfg.Get()
						go func() {
							err := app.Client.UpdateMarketSources(context.Background(), cfg)
							state.PostUI(uiCtx, func() {
								busy.Set(false)
								if err != nil {
									errMsg.Set(err.Error())
									return
								}
								statusMsg.Set("行情数据源优先级已保存")
							})
						}()
					})
				})
			})
		})

		// Tab 3: Notifications (Save + Test)
		ui.Show(func() bool { return activeTab.Get() == 3 }, func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
				ui.Checkbox(tgEnabled, "启用 Telegram 推送")
				ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
					ui.TextInput(tgToken).Placeholder("Bot Token").Password(true).Style(theme.InputStyle, s.Grow(1), s.Height(36))
					ui.TextInput(tgChatID).Placeholder("Chat ID").Style(theme.InputStyle, s.Width(120), s.Height(36))
					ui.TextInput(tgPriceThreshold).Placeholder("波动%").Style(theme.InputStyle, s.Width(72), s.Height(36))
					ui.Button("测试").Style(theme.BtnSecondaryStyle, s.Height(36)).Disabled(busy).OnClick(func() {
						busy.Set(true)
						errMsg.Set("")
						tok, cid := strings.TrimSpace(tgToken.Get()), strings.TrimSpace(tgChatID.Get())
						go func() {
							res, err := app.Client.TestTelegramConnection(context.Background(), tok, cid)
							state.PostUI(uiCtx, func() {
								busy.Set(false)
								if err != nil {
									errMsg.Set(err.Error())
								} else if !res.Success {
									errMsg.Set(res.Error)
								} else {
									statusMsg.Set("Telegram 连接成功：" + res.BotName)
								}
							})
						}()
					})
				})

				ui.Checkbox(barkEnabled, "启用 Bark iOS 推送")
				ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
					ui.TextInput(barkKey).Placeholder("Device Key").Password(true).Style(theme.InputStyle, s.Grow(1), s.Height(36))
					ui.TextInput(barkURL).Placeholder("Server URL").Style(theme.InputStyle, s.Width(170), s.Height(36))
					ui.Button("测试").Style(theme.BtnSecondaryStyle, s.Height(36)).Disabled(busy).OnClick(func() {
						busy.Set(true)
						errMsg.Set("")
						key, srv := strings.TrimSpace(barkKey.Get()), strings.TrimSpace(barkURL.Get())
						go func() {
							res, err := app.Client.TestBarkConnection(context.Background(), key, srv)
							state.PostUI(uiCtx, func() {
								busy.Set(false)
								if err != nil {
									errMsg.Set(err.Error())
								} else if !res.Success {
									errMsg.Set(res.Error)
								} else {
									statusMsg.Set("Bark 推送测试成功")
								}
							})
						}()
					})
				})

				ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
					ui.PrimaryButton("保存通知配置").Style(theme.BtnPrimaryStyle).Disabled(busy).OnClick(func() {
						savePortfolioMap(map[string]string{
							"telegram_enabled":         strconv.FormatBool(tgEnabled.Get()),
							"telegram_bot_token":       strings.TrimSpace(tgToken.Get()),
							"telegram_chat_id":         strings.TrimSpace(tgChatID.Get()),
							"telegram_price_threshold": strings.TrimSpace(tgPriceThreshold.Get()),
							"bark_enabled":             strconv.FormatBool(barkEnabled.Get()),
							"bark_device_key":          strings.TrimSpace(barkKey.Get()),
							"bark_server_url":          strings.TrimSpace(barkURL.Get()),
						}, "通知配置已保存")
					})
				})
			})
		})

		// Tab 4: Security (Passkey + Admin OIDC/WebAuthn)
		ui.Show(func() bool { return activeTab.Get() == 4 }, func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
				ui.Text("通行密钥 (Passkey)").Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(theme.ColorTextPrimary))
				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					ui.Dynamic(func() {
						creds := passkeys.Get()
						if len(creds) == 0 {
							ui.Text("尚未绑定任何 Passkey").Style(s.FontSize(12), s.TextColor(theme.ColorTextSubtle))
							return
						}
						for _, cr := range creds {
							c := cr
							ui.Row().Style(s.Width(s.Fill), s.Radius(8), s.BorderWidth(1), s.BorderColor(theme.ColorBorderLight), s.Padding(6, 10), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
								ui.Text(c.Name).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(theme.ColorTextPrimary))
								ui.Button("移除").Style(theme.BtnGhostStyle, s.Height(24), s.FontSize(11), s.TextColor(theme.ColorRedText)).OnClick(func() {
									cid := c.ID
									go func() {
										if err := app.Client.DeleteWebAuthnCredential(context.Background(), cid); err == nil {
											loadExtendedSettings()
										}
									}()
								})
							})
						}
					})
				})

				ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
					ui.TextInput(passkeyName).Placeholder("设备名称，如：MacBook Touch ID").Style(theme.InputStyle, s.Grow(1), s.Height(36))
					ui.PrimaryButton("注册新 Passkey").Style(theme.BtnPrimaryStyle, s.Height(36)).Disabled(busy).OnClick(func() {
						busy.Set(true)
						errMsg.Set("")
						n := strings.TrimSpace(passkeyName.Get())
						if n == "" {
							n = "MyGo Passkey"
						}
						go func() {
							ctx := context.Background()
							opts, err := app.Client.WebAuthnRegisterStart(ctx, n)
							if err == nil {
								var att json.RawMessage
								att, err = platform.RegisterPasskey(ctx, opts)
								if err == nil {
									err = app.Client.WebAuthnRegisterFinish(ctx, att)
								}
							}
							state.PostUI(uiCtx, func() {
								busy.Set(false)
								if err != nil {
									errMsg.Set(err.Error())
									return
								}
								passkeyName.Set("")
								statusMsg.Set("Passkey 注册成功")
								loadExtendedSettings()
							})
						}()
					})
				})

				// Admin-only OIDC & WebAuthn System Config
				ui.Show(func() bool {
					u := app.User.Get()
					return u != nil && u.Role == "admin"
				}, func() {
					ui.Column().Style(s.Width(s.Fill), s.Padding(10, 0, 0, 0), s.BorderWidth(1, 0, 0, 0), s.BorderColor(theme.ColorBorderLight), s.Gap(8)).Children(func() {
						ui.Text("管理员系统安全配置 (OIDC / WebAuthn)").Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(theme.ColorTextPrimary))
						ui.Checkbox(oidcEnabled, "启用 OIDC / SSO 单点登录")
						ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
							ui.TextInput(oidcIssuer).Placeholder("Issuer URL").Style(theme.InputStyle, s.Grow(1), s.Height(34))
							ui.TextInput(oidcClientID).Placeholder("Client ID").Style(theme.InputStyle, s.Width(140), s.Height(34))
							ui.TextInput(oidcSecret).Placeholder("Client Secret").Password(true).Style(theme.InputStyle, s.Width(140), s.Height(34))
						})
						ui.TextInput(oidcRedirect).Placeholder("Redirect URL").Style(theme.InputStyle, s.Height(34))

						ui.Checkbox(waEnabled, "启用 WebAuthn Passkey 登录")
						ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
							ui.TextInput(waRPID).Placeholder("RP ID (如 example.com)").Style(theme.InputStyle, s.Width(180), s.Height(34))
							ui.TextInput(waOrigins).Placeholder("RP Origins (逗号分隔)").Style(theme.InputStyle, s.Grow(1), s.Height(34))
						})

						ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
							ui.PrimaryButton("保存安全配置").Style(theme.BtnPrimaryStyle, s.Height(34)).Disabled(busy).OnClick(func() {
								busy.Set(true)
								errMsg.Set("")
								var origins []string
								for _, part := range strings.Split(waOrigins.Get(), ",") {
									if tr := strings.TrimSpace(part); tr != "" {
										origins = append(origins, tr)
									}
								}
								oc := api.OIDCConfig{
									Enabled:      oidcEnabled.Get(),
									Issuer:       strings.TrimSpace(oidcIssuer.Get()),
									ClientID:     strings.TrimSpace(oidcClientID.Get()),
									ClientSecret: strings.TrimSpace(oidcSecret.Get()),
									RedirectURL:  strings.TrimSpace(oidcRedirect.Get()),
								}
								wc := api.WebAuthnConfig{
									Enabled:   waEnabled.Get(),
									RPID:      strings.TrimSpace(waRPID.Get()),
									RPOrigins: origins,
								}
								go func() {
									ctx := context.Background()
									_, err1 := app.Client.UpdateOIDCConfig(ctx, oc)
									_, err2 := app.Client.UpdateWebAuthnConfig(ctx, wc)
									state.PostUI(uiCtx, func() {
										busy.Set(false)
										if err1 != nil {
											errMsg.Set(err1.Error())
										} else if err2 != nil {
											errMsg.Set(err2.Error())
										} else {
											statusMsg.Set("系统安全配置已保存")
										}
									})
								}()
							})
						})
					})
				})
			})
		})

		// Tab 5: Data & Backup
		ui.Show(func() bool { return activeTab.Get() == 5 }, func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
				ui.Text("当前组合 CSV 导入与导出").Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(theme.ColorTextPrimary))
				ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Wrap(true), s.Align(s.Center)).Children(func() {
					ui.Select(csvType, csvExportOptions).Style(s.Width(130), s.Height(36))
					ui.Button("导出所选 CSV").Style(theme.BtnSecondaryStyle, s.Height(36)).Disabled(busy).OnClick(func() {
						p := app.CurrentPortfolio.Get()
						if p == nil {
							return
						}
						busy.Set(true)
						errMsg.Set("")
						pid, ct := p.ID, csvType.Get()
						go func() {
							raw, err := app.Client.ExportPortfolioCSVRaw(context.Background(), pid, ct)
							state.PostUI(uiCtx, func() {
								busy.Set(false)
								if err != nil {
									errMsg.Set(err.Error())
									return
								}
								if err := platform.DownloadBytes(ct+".csv", "text/csv;charset=utf-8", raw); err != nil {
									errMsg.Set(err.Error())
									return
								}
								statusMsg.Set("已导出 " + ct + ".csv")
							})
						}()
					})

					ui.Button("下载导入模板").Style(theme.BtnSecondaryStyle, s.Height(36)).Disabled(busy).OnClick(func() {
						p := app.CurrentPortfolio.Get()
						if p == nil {
							return
						}
						busy.Set(true)
						pid := p.ID
						go func() {
							raw, err := app.Client.DownloadHoldingsCSVTemplateRaw(context.Background(), pid)
							state.PostUI(uiCtx, func() {
								busy.Set(false)
								if err != nil {
									errMsg.Set(err.Error())
									return
								}
								_ = platform.DownloadBytes("holdings-template.csv", "text/csv;charset=utf-8", raw)
								statusMsg.Set("已下载 CSV 导入模板")
							})
						}()
					})

					ui.PrimaryButton("选择 CSV 导入（含预检）").Style(theme.BtnPrimaryStyle, s.Height(36)).Disabled(busy).OnClick(func() {
						p := app.CurrentPortfolio.Get()
						if p == nil {
							return
						}
						busy.Set(true)
						errMsg.Set("")
						pid := p.ID
						go func() {
							_, content, err := platform.PickTextFile(context.Background(), ".csv,text/csv")
							if err != nil {
								state.PostUI(uiCtx, func() {
									busy.Set(false)
									errMsg.Set(err.Error())
								})
								return
							}
							preview, err := app.Client.ImportHoldingsCSV(context.Background(), pid, content, true, true)
							state.PostUI(uiCtx, func() {
								busy.Set(false)
								if err != nil {
									errMsg.Set(err.Error())
									return
								}
								msg := fmt.Sprintf("预检结果：共 %d 行（新增 %d、合并 %d、错误 %d），是否确认写入？", preview.TotalRows, preview.CreateCount, preview.MergeCount, preview.ErrorCount)
								app.AskConfirm("确认导入 CSV 持仓", msg, "确认导入", false, func() {
									busy.Set(true)
									go func() {
										res, err2 := app.Client.ImportHoldingsCSV(context.Background(), pid, content, false, true)
										state.PostUI(uiCtx, func() {
											busy.Set(false)
											if err2 != nil {
												errMsg.Set(err2.Error())
												return
											}
											doneText := fmt.Sprintf("导入完成：新增 %d、合并 %d、错误 %d", res.CreateCount, res.MergeCount, res.ErrorCount)
											statusMsg.Set(doneText)
											if uiCtx != nil {
												uiCtx.Toast(doneText)
											}
											app.LoadPortfolioData(uiCtx, pid)
										})
									}()
								})
							})
						}()
					})
				})

				ui.Text("全局数据备份与恢复").Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(theme.ColorTextPrimary))
				ui.Checkbox(backupIncludeSecrets, "导出备份时包含账户同步凭据（敏感）")
				ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Wrap(true), s.Align(s.Center)).Children(func() {
					ui.Button("导出全局备份 (JSON)").Style(theme.BtnSecondaryStyle, s.Height(36)).Disabled(busy).OnClick(func() {
						busy.Set(true)
						errMsg.Set("")
						inc := backupIncludeSecrets.Get()
						go func() {
							raw, err := app.Client.ExportBackupRaw(context.Background(), inc)
							state.PostUI(uiCtx, func() {
								busy.Set(false)
								if err != nil {
									errMsg.Set(err.Error())
									return
								}
								if err := platform.DownloadBytes("portfolio-backup.json", "application/json", raw); err != nil {
									errMsg.Set(err.Error())
									return
								}
								statusMsg.Set("已导出全局备份 portfolio-backup.json")
								if uiCtx != nil {
									uiCtx.Toast("已导出全局备份")
								}
							})
						}()
					})

					ui.Select(restoreMode, restoreModeOptions).Style(s.Width(110), s.Height(36))
					ui.Button("选择备份恢复（含预检）").Style(theme.BtnSecondaryStyle, s.Height(36)).Disabled(busy).OnClick(func() {
						busy.Set(true)
						errMsg.Set("")
						mode := restoreMode.Get()
						go func() {
							_, content, err := platform.PickTextFile(context.Background(), ".json,application/json")
							if err != nil {
								state.PostUI(uiCtx, func() {
									busy.Set(false)
									errMsg.Set(err.Error())
								})
								return
							}
							preview, err := app.Client.RestoreBackup(context.Background(), mode, true, json.RawMessage(content))
							state.PostUI(uiCtx, func() {
								busy.Set(false)
								if err != nil {
									errMsg.Set(err.Error())
									return
								}
								warnHint := ""
								if len(preview.Warnings) > 0 {
									warnHint = fmt.Sprintf("（含 %d 条警告）", len(preview.Warnings))
								}
								app.AskConfirm("确认恢复全局备份", "预检通过"+warnHint+"，将以 "+mode+" 模式恢复数据，是否继续？", "确认恢复", mode == "replace", func() {
									busy.Set(true)
									go func() {
										_, err2 := app.Client.RestoreBackup(context.Background(), mode, false, json.RawMessage(content))
										state.PostUI(uiCtx, func() {
											busy.Set(false)
											if err2 != nil {
												errMsg.Set(err2.Error())
												return
											}
											statusMsg.Set("备份恢复成功 (" + mode + ")")
											if uiCtx != nil {
												uiCtx.Toast("全局备份恢复成功")
											}
											app.LoadWorkspace(uiCtx)
										})
									}()
								})
							})
						}()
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
	})
}

func targetField(label string, sig *ui.Signal[string]) {
	ui.Column().Style(s.Gap(4)).Children(func() {
		ui.Text(label).Style(theme.LabelStyle)
		ui.TextInput(sig).Style(theme.InputStyle, s.Height(34))
	})
}
