package views

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"portfolio-management/client/internal/api"
	"portfolio-management/client/internal/domain"
	"portfolio-management/client/internal/state"
	"portfolio-management/client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var holdingsSortOptions = []string{"默认排序", "当前市值", "盈亏金额", "收益率", "净投入", "代码/名称", "资产大类"}
var holdingsSortLabelToKey = map[string]string{
	"默认排序":  "default",
	"当前市值":  "value",
	"盈亏金额":  "pnl",
	"收益率":   "pnl_pct",
	"净投入":   "cost",
	"代码/名称": "name",
	"资产大类":  "asset",
}

// HoldingsCardView renders the holdings list, search/category/tag/account/currency/PnL filters, sorting, expandable lots, and full trade actions.
func HoldingsCardView(app *state.AppState) {
	uiCtx := ui.Current()

	sortLabel := ui.NewSignal("默认排序")
	ui.Watch(sortLabel.Get, func(lbl, _ string) {
		if key, ok := holdingsSortLabelToKey[lbl]; ok {
			app.P0.HoldingsSort.Set(key)
			if key == "name" || key == "asset" {
				app.P0.HoldingsSortDir.Set("asc")
			} else if key != "default" && app.P0.HoldingsSortDir.Peek() == "" {
				app.P0.HoldingsSortDir.Set("desc")
			}
		}
	})

	ui.Column().Style(theme.CardStyle, s.Width(s.Fill)).Children(func() {
		// Card Header
		ui.Row().Style(
			s.Width(s.Fill),
			s.Padding(14, 20),
			s.BorderWidth(0, 0, 1, 0),
			s.BorderColor(theme.ColorBorderLight),
			s.Align(s.Center),
			s.Justify(s.SpaceBetween),
			s.Gap(12),
			s.Wrap(true),
		).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text("资产明细").Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(theme.ColorTextPrimary))
				ui.Text(func() string {
					return fmt.Sprintf("%d 项", len(filteredHoldings(app)))
				}).Style(
					s.FontSize(11),
					s.FontWeight(s.Medium),
					s.TextColor(theme.ColorTextMuted),
					s.Background(theme.ColorPillBg),
					s.Radius(6),
					s.Padding(3, 8),
				)
				ui.Show(func() bool { return hasActiveHoldingsFilter(app) }, func() {
					ui.Text(func() string {
						return "筛选合计 " + filteredSummaryDisplay(app)
					}).Style(
						s.FontSize(11),
						theme.FontMono,
						s.TextColor(theme.ColorIndigoText),
						s.Background(theme.ColorIndigoBg),
						s.Radius(6),
						s.Padding(3, 8),
						privacyBlurAttr(app),
					)
				})
			})

			ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
				ui.Button("标签管理").Style(theme.BtnSecondaryStyle, s.Height(34), s.Radius(10), s.FontSize(12), s.Padding(0, 12)).OnClick(func() {
					app.P0.ShowTagManager.Set(true)
				})
				ui.Row().Style(
					theme.BtnSecondaryStyle,
					s.Height(34),
					s.Radius(10),
					s.Padding(0, 12),
					s.Gap(6),
				).OnClick(func() {
					if app.SyncStatus.Get().Syncing {
						return
					}
					app.TriggerSync(uiCtx)
					if uiCtx != nil {
						uiCtx.Toast("已触发价格同步")
					}
				}).Children(func() {
					ui.Icon(theme.IconRefresh()).Style(s.Width(13), s.Height(13))
					ui.Text(func() string {
						st := app.SyncStatus.Get()
						if st.Syncing {
							return "同步中..."
						}
						if st.LastSyncErr != "" {
							return "同步失败"
						}
						return "同步价格"
					}).Style(s.FontSize(12), s.FontWeight(s.Medium))
				})
				ui.PrimaryButton("+ 录入资产").Style(theme.BtnPrimaryStyle, s.Height(34), s.Radius(10), s.FontSize(12), s.Padding(0, 14)).OnClick(func() {
					app.ShowAddHoldingModal.Set(true)
				})
			})
		})

		// Toolbar: Row 1 (Search + Sort) + Row 2 (Asset Pills) + Row 3 (PnL/Currency/Account/Tag Filters)
		ui.Column().Style(
			s.Width(s.Fill),
			s.Padding(12, 20),
			s.BorderWidth(0, 0, 1, 0),
			s.BorderColor(theme.ColorBorderLight),
			s.Background(s.Hex("#FAFBFD")),
			s.Gap(10),
		).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(10), s.Wrap(true)).Children(func() {
				ui.TextInput(app.HoldingsSearch).
					Placeholder("搜索代码、名称、账户、标签...").
					Style(theme.InputStyle, s.Grow(1), s.MinWidth(220), s.Height(34))

				ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
					ui.Select(sortLabel, holdingsSortOptions).Style(s.Width(112), s.Height(34))
					ui.Button(func() string {
						if app.P0.HoldingsSortDir.Get() == "asc" {
							return "↑ 升序"
						}
						return "↓ 降序"
					}).Style(theme.BtnSecondaryStyle, s.Height(34), s.FontSize(11), s.Padding(0, 10)).OnClick(func() {
						if app.P0.HoldingsSort.Peek() == "default" {
							sortLabel.Set("当前市值")
							app.P0.HoldingsSort.Set("value")
							app.P0.HoldingsSortDir.Set("desc")
							return
						}
						if app.P0.HoldingsSortDir.Get() == "asc" {
							app.P0.HoldingsSortDir.Set("desc")
						} else {
							app.P0.HoldingsSortDir.Set("asc")
						}
					})
				})
			})

			ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true)).Children(func() {
				filterPill("全部", "all", app)
				for _, id := range api.AssetOrder {
					info := api.AssetDefinitions[id]
					filterPill(info.Name, string(id), app)
				}
			})

			// Secondary filter row: PnL + Currency + Account + Reset
			ui.Dynamic(func() {
				all := app.Holdings.Get()
				currSet := map[string]bool{}
				var currencies []string
				for _, h := range all {
					if !h.Hidden && h.Currency != "" && !currSet[h.Currency] {
						currSet[h.Currency] = true
						currencies = append(currencies, h.Currency)
					}
				}
				sort.Strings(currencies)
				accounts := app.Accounts.Get()

				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6), s.Wrap(true)).Children(func() {
					ui.Text("盈亏：").Style(s.FontSize(11), s.TextColor(theme.ColorTextSubtle))
					pnlFilterPill("全部盈亏", "all", app)
					pnlFilterPill("仅盈利", "profit", app)
					pnlFilterPill("仅亏损", "loss", app)

					if len(currencies) > 1 {
						ui.Text("币种：").Style(s.FontSize(11), s.TextColor(theme.ColorTextSubtle), s.Padding(0, 0, 0, 6))
						currencyFilterPill("全部币种", "all", app)
						for _, c := range currencies {
							currencyFilterPill(c, c, app)
						}
					}

					if len(accounts) > 1 {
						ui.Text("账户：").Style(s.FontSize(11), s.TextColor(theme.ColorTextSubtle), s.Padding(0, 0, 0, 6))
						accountFilterPill("全部账户", "all", app)
						for _, acc := range accounts {
							accountFilterPill(acc.Name, acc.ID, app)
						}
					}

					if hasActiveHoldingsFilter(app) {
						ui.Button("重置筛选").Style(theme.BtnGhostStyle, s.Height(24), s.FontSize(11), s.TextColor(theme.ColorIndigoText)).OnClick(func() {
							app.HoldingsSearch.Set("")
							app.HoldingsAssetFilter.Set("all")
							app.P0.HoldingsTagFilter.Set("all")
							app.P0.HoldingsAccountFilter.Set("all")
							app.P0.HoldingsCurrencyFilter.Set("all")
							app.P0.HoldingsPnlFilter.Set("all")
							sortLabel.Set("默认排序")
							app.P0.HoldingsSort.Set("default")
							app.P0.HoldingsSortDir.Set("desc")
						})
					}
				})
			})

			// Tag filter pills when tags exist
			ui.Dynamic(func() {
				tags := app.P0.Tags.Get()
				if len(tags) == 0 {
					return
				}
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6), s.Wrap(true)).Children(func() {
					ui.Text("标签：").Style(s.FontSize(11), s.TextColor(theme.ColorTextSubtle))
					tagFilterPill("全部标签", "all", app)
					for _, tg := range tags {
						tagFilterPill(tg.Name, tg.ID, app)
					}
					tagFilterPill("未打标", "untagged", app)
				})
			})
		})

		// Holdings List
		ui.Column().Style(s.Width(s.Fill), s.Padding(12, 20), s.Gap(8)).Children(func() {
			ui.Dynamic(func() {
				items := filteredHoldings(app)
				if len(items) == 0 {
					ui.Column().Style(s.Width(s.Fill), s.Padding(32), s.Align(s.Center), s.Gap(6)).Children(func() {
						ui.Text("暂无匹配的持仓记录").Style(s.FontSize(13), s.TextColor(theme.ColorTextSubtle))
						ui.Text("点击右上角「+ 新增持仓」添加第一笔资产").Style(s.FontSize(12), s.TextColor(theme.ColorTextHint))
					})
					return
				}

				for _, holding := range items {
					h := holding
					info := api.AssetDefinitions[h.AssetID]
					valD := domain.ParseDecimal(h.Value)
					costD := domain.ParseDecimal(h.Cost)
					pnlD := valD.Sub(costD)
					pnlPct := 0.0
					if costD.IsPositive() {
						pnlPct = pnlD.Div(costD).InexactFloat64() * 100
					}
					isExpanded := app.ExpandedHoldingID.Get() == h.ID
					title := h.Name
					if title == "" {
						title = h.Symbol
					}
					if title == "" {
						title = "手工资产"
					}

					ui.Column().Style(
						s.Width(s.Fill),
						s.Radius(12),
						s.BorderWidth(1),
						s.BorderColor(theme.ColorBorderLight),
						s.Background(theme.ColorSurface),
						s.Padding(12, 16),
						s.Gap(10),
					).Children(func() {
						// Main Holding Row
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12), s.Wrap(true)).Children(func() {
							// Identity + Tag Badges
							ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
								assetIconBox(h.AssetID, 30)
								ui.Column().Style(s.Gap(3)).Children(func() {
									ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Wrap(true)).Children(func() {
										ui.Text(title).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(theme.ColorTextPrimary))
										if h.Symbol != "" {
											ui.Text(h.Symbol).Style(s.FontSize(11), s.TextColor(theme.ColorTextSubtle), s.Background(theme.ColorPillBg), s.Radius(5), s.Padding(2, 6))
										}
										ui.Text(h.Currency).Style(s.FontSize(10), s.TextColor(s.Hex("#0369A1")), s.Background(s.Hex("#F0F9FF")), s.Radius(5), s.Padding(2, 6))
										for _, tg := range h.Tags {
											col := tg.Color
											if col == "" {
												col = "#4F46E5"
											}
											ui.Text(tg.Name).Style(s.FontSize(10), s.TextColor(s.Hex(col)), s.Background(theme.ColorPillBg), s.Radius(5), s.Padding(2, 6))
										}
									})
									ui.Text(fmt.Sprintf("%s · 份额 %s · 现价 %s", info.Name, domain.FormatShares(h.Shares), domain.FormatCurrency(h.Price, h.Currency))).Style(
										s.FontSize(11),
										s.TextColor(theme.ColorTextSubtle),
									)
								})
							})

							// Valuation & Full Actions
							ui.Row().Style(s.Align(s.Center), s.Gap(16), s.Wrap(true)).Children(func() {
								ui.Column().Style(s.Align(s.End), s.Gap(2)).Children(func() {
									ui.Text(domain.FormatCurrencyDecimal(valD, h.Currency)).Style(
										s.FontSize(14),
										s.FontWeight(s.Semibold),
										s.TextColor(theme.ColorTextPrimary),
										privacyBlurAttr(app),
									)
									ui.Text(domain.FormatSignedCurrency(pnlD, h.Currency) + " (" + domain.FormatSignedPercent(pnlPct, 2) + ")").Style(
										s.FontSize(11),
										s.FontWeight(s.Medium),
										s.TextColor(profitColor(app, pnlD)),
										privacyBlurAttr(app),
									)
								})

								ui.Row().Style(s.Align(s.Center), s.Gap(3), s.Wrap(true)).Children(func() {
									ui.Button("买入").Style(theme.BtnGhostStyle, s.Height(28), s.FontSize(11), s.Padding(0, 8)).OnClick(func() {
										copyH := h
										app.P0.BuyTarget.Set(&copyH)
									})
									ui.Button("卖出").Style(theme.BtnGhostStyle, s.Height(28), s.FontSize(11), s.Padding(0, 8)).OnClick(func() {
										copyH := h
										app.SellTarget.Set(&copyH)
									})
									ui.Button("分红").Style(theme.BtnGhostStyle, s.Height(28), s.FontSize(11), s.Padding(0, 8)).OnClick(func() {
										copyH := h
										app.DividendTarget.Set(&copyH)
									})
									ui.Button("改成本").Style(theme.BtnGhostStyle, s.Height(28), s.FontSize(11), s.Padding(0, 8)).OnClick(func() {
										copyH := h
										app.P0.EditCostTarget.Set(&copyH)
									})
									if h.Symbol == "" {
										ui.Button("调估值").Style(theme.BtnGhostStyle, s.Height(28), s.FontSize(11), s.Padding(0, 8)).OnClick(func() {
											copyH := h
											app.P0.ValuationTarget.Set(&copyH)
										})
									}
									ui.Button("标签").Style(theme.BtnGhostStyle, s.Height(28), s.FontSize(11), s.Padding(0, 8)).OnClick(func() {
										copyH := h
										app.P0.TagTargetHolding.Set(&copyH)
									})
									if len(app.Portfolios.Get()) > 1 || len(app.Accounts.Get()) > 1 {
										ui.Button("移动").Style(theme.BtnGhostStyle, s.Height(28), s.FontSize(11), s.Padding(0, 8)).OnClick(func() {
											copyH := h
											app.P0.MoveTarget.Set(&copyH)
										})
									}
									ui.Button(func() string {
										if isExpanded {
											return "收起"
										}
										return "批次"
									}).Style(theme.BtnGhostStyle, s.Height(28), s.FontSize(11), s.Padding(0, 8)).OnClick(func() {
										if app.ExpandedHoldingID.Get() == h.ID {
											app.ExpandedHoldingID.Set("")
										} else {
											app.ExpandedHoldingID.Set(h.ID)
											if p := app.CurrentPortfolio.Get(); p != nil {
												pid, hid := p.ID, h.ID
												go func() {
													if divs, err := app.Client.FetchDividends(context.Background(), pid, hid); err == nil {
														state.PostUI(uiCtx, func() {
															cur := app.P0.HoldingDividends.Peek()
															next := make(map[string][]api.Dividend, len(cur)+1)
															for k, v := range cur {
																next[k] = v
															}
															next[hid] = divs
															app.P0.HoldingDividends.Set(next)
														})
													}
												}()
											}
										}
									})
									ui.Button("删除").Style(
										theme.BtnGhostStyle,
										s.Height(28),
										s.FontSize(11),
										s.Padding(0, 8),
										s.TextColor(theme.ColorRedText),
									).OnClick(func() {
										p := app.CurrentPortfolio.Get()
										if p == nil {
											return
										}
										pid, hid, hname := p.ID, h.ID, title
										app.AskConfirm("删除持仓", "确定要删除持仓「"+hname+"」及其所有交易批次吗？", "删除", true, func() {
											go func() {
												if err := app.Client.DeleteHolding(context.Background(), pid, hid); err == nil {
													state.PostUI(uiCtx, func() {
														if uiCtx != nil {
															uiCtx.Toast("已删除持仓 " + hname)
														}
													})
													app.LoadPortfolioData(uiCtx, pid)
												}
											}()
										})
									})
								})
							})
						})

						// Expanded Lots & Dividend History Section
						if isExpanded {
							editingLotID := ui.NewSignal("")
							editLotDate := ui.NewSignal("")
							editLotShares := ui.NewSignal("")
							editLotCost := ui.NewSignal("")
							editLotFee := ui.NewSignal("")

							ui.Column().Style(
								s.Width(s.Fill),
								s.Padding(10, 12),
								s.Radius(10),
								s.Background(theme.ColorSurfaceMuted),
								s.Gap(8),
							).Children(func() {
								ui.Text(fmt.Sprintf("交易批次明细（共 %d 条）", len(h.Lots))).Style(
									s.FontSize(11),
									s.FontWeight(s.Semibold),
									s.TextColor(theme.ColorTextSecondary),
								)
								if len(h.Lots) == 0 {
									ui.Text("暂无独立批次记录").Style(s.FontSize(11), s.TextColor(theme.ColorTextHint))
								}
								ui.Dynamic(func() {
									curEdit := editingLotID.Get()
									for _, lot := range h.Lots {
										lt := lot
										if curEdit == lt.ID {
											ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true), s.Align(s.Center)).Children(func() {
												ui.TextInput(editLotDate).Placeholder("日期").Style(theme.InputStyle, s.Width(104), s.Height(30))
												ui.TextInput(editLotShares).Placeholder("份额").Style(theme.InputStyle, s.Width(84), s.Height(30))
												ui.TextInput(editLotCost).Placeholder("成本").Style(theme.InputStyle, s.Width(90), s.Height(30))
												ui.TextInput(editLotFee).Placeholder("手续费").Style(theme.InputStyle, s.Width(72), s.Height(30))
												ui.PrimaryButton("保存").Style(theme.BtnPrimaryStyle, s.Height(28), s.FontSize(11)).OnClick(func() {
													p := app.CurrentPortfolio.Get()
													if p == nil {
														return
													}
													pid, hid, lid := p.ID, h.ID, lt.ID
													updates := map[string]any{
														"date":   strings.TrimSpace(editLotDate.Get()),
														"shares": strings.TrimSpace(editLotShares.Get()),
														"cost":   strings.TrimSpace(editLotCost.Get()),
														"fee":    strings.TrimSpace(editLotFee.Get()),
													}
													go func() {
														if _, err := app.Client.UpdateLot(context.Background(), pid, hid, lid, updates); err == nil {
															state.PostUI(uiCtx, func() {
																editingLotID.Set("")
																if uiCtx != nil {
																	uiCtx.Toast("交易批次已更新")
																}
															})
															app.LoadPortfolioData(uiCtx, pid)
														}
													}()
												})
												ui.Button("取消").Style(theme.BtnGhostStyle, s.Height(28), s.FontSize(11)).OnClick(func() { editingLotID.Set("") })
											})
											continue
										}

										lotType := "买入"
										if lt.Type == "sell" {
											lotType = "卖出"
										} else if lt.Type == "valuation" {
											lotType = "估值调整"
										}
										ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
											ui.Text(fmt.Sprintf("[%s] %s · 份额 %s · 成本 %s", lotType, lt.Date, domain.FormatShares(lt.Shares), domain.FormatCurrency(lt.Cost, h.Currency))).Style(
												s.FontSize(11),
												s.TextColor(theme.ColorTextSecondary),
												theme.FontMono,
												privacyBlurAttr(app),
											)
											ui.Row().Style(s.Gap(4)).Children(func() {
												ui.Button("编辑").Style(theme.BtnGhostStyle, s.Height(24), s.FontSize(11)).OnClick(func() {
													editingLotID.Set(lt.ID)
													editLotDate.Set(lt.Date)
													editLotShares.Set(lt.Shares)
													editLotCost.Set(lt.Cost)
													editLotFee.Set(lt.Fee)
												})
												ui.Button("删除批次").Style(theme.BtnGhostStyle, s.Height(24), s.FontSize(11), s.TextColor(theme.ColorRedText)).OnClick(func() {
													p := app.CurrentPortfolio.Get()
													if p == nil {
														return
													}
													pid, hid, lid := p.ID, h.ID, lt.ID
													app.AskConfirm("删除交易批次", "确定要删除 "+lt.Date+" 的交易批次吗？", "删除", true, func() {
														go func() {
															if _, err := app.Client.DeleteLot(context.Background(), pid, hid, lid); err == nil {
																state.PostUI(uiCtx, func() {
																	if uiCtx != nil {
																		uiCtx.Toast("已删除交易批次")
																	}
																})
																app.LoadPortfolioData(uiCtx, pid)
															}
														}()
													})
												})
											})
										})
									}
								})

								// Dividend History list for this holding
								ui.Dynamic(func() {
									divs := app.P0.HoldingDividends.Get()[h.ID]
									if len(divs) == 0 {
										return
									}
									ui.Column().Style(s.Width(s.Fill), s.Padding(8, 0, 0, 0), s.BorderWidth(1, 0, 0, 0), s.BorderColor(theme.ColorBorderLight), s.Gap(4)).Children(func() {
										ui.Text(fmt.Sprintf("历史分红记录（共 %d 条）", len(divs))).Style(
											s.FontSize(11),
											s.FontWeight(s.Semibold),
											s.TextColor(theme.ColorTextSecondary),
										)
										for _, dv := range divs {
											d := dv
											dtype := "现金分红"
											if d.Type == "reinvest" {
												dtype = "红利再投"
											}
											ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
												ui.Text(fmt.Sprintf("[%s] %s · 税前 %s · 净额 %s", dtype, d.PaymentDate, domain.FormatCurrency(d.GrossAmount, h.Currency), domain.FormatCurrency(d.NetAmount, h.Currency))).Style(
													s.FontSize(11),
													s.TextColor(theme.ColorTextSecondary),
													theme.FontMono,
													privacyBlurAttr(app),
												)
												ui.Button("删除分红").Style(theme.BtnGhostStyle, s.Height(24), s.FontSize(11), s.TextColor(theme.ColorRedText)).OnClick(func() {
													p := app.CurrentPortfolio.Get()
													if p == nil {
														return
													}
													pid, did, hid := p.ID, d.ID, h.ID
													app.AskConfirm("删除分红记录", "确定要删除 "+d.PaymentDate+" 的分红记录吗？", "删除", true, func() {
														go func() {
															if err := app.Client.DeleteDividend(context.Background(), pid, did); err == nil {
																if refreshed, err2 := app.Client.FetchDividends(context.Background(), pid, hid); err2 == nil {
																	state.PostUI(uiCtx, func() {
																		cur := app.P0.HoldingDividends.Peek()
																		next := make(map[string][]api.Dividend, len(cur))
																		for k, v := range cur {
																			next[k] = v
																		}
																		next[hid] = refreshed
																		app.P0.HoldingDividends.Set(next)
																		if uiCtx != nil {
																			uiCtx.Toast("已删除分红记录")
																		}
																	})
																}
																app.LoadPortfolioData(uiCtx, pid)
															}
														}()
													})
												})
											})
										}
									})
								})
							})
						}
					})
				}
			})
		})
	})
}

func hasActiveHoldingsFilter(app *state.AppState) bool {
	return strings.TrimSpace(app.HoldingsSearch.Get()) != "" ||
		app.HoldingsAssetFilter.Get() != "all" ||
		app.P0.HoldingsTagFilter.Get() != "all" ||
		app.P0.HoldingsAccountFilter.Get() != "all" ||
		app.P0.HoldingsCurrencyFilter.Get() != "all" ||
		app.P0.HoldingsPnlFilter.Get() != "all"
}

func filteredSummaryDisplay(app *state.AppState) string {
	items := filteredHoldings(app)
	displayCur := app.Settings.Get().DisplayCurrency
	if displayCur == "" {
		displayCur = "CNY"
	}
	rates := app.ExchangeRates.Get()
	total := domain.ParseDecimal("0")
	for _, h := range items {
		val := domain.ParseDecimal(h.Value)
		if h.Currency != "" && h.Currency != displayCur {
			if rStr, ok := rates[h.Currency]; ok {
				r := domain.ParseDecimal(rStr)
				if r.IsPositive() {
					val = val.Mul(r)
				}
			}
		}
		total = total.Add(val)
	}
	return domain.FormatCurrencyDecimal(total, displayCur)
}

func filteredHoldings(app *state.AppState) []api.MergedHolding {
	all := app.Holdings.Get()
	assetFilter := app.HoldingsAssetFilter.Get()
	tagFilter := app.P0.HoldingsTagFilter.Get()
	accountFilter := app.P0.HoldingsAccountFilter.Get()
	currencyFilter := app.P0.HoldingsCurrencyFilter.Get()
	pnlFilter := app.P0.HoldingsPnlFilter.Get()
	query := strings.ToLower(strings.TrimSpace(app.HoldingsSearch.Get()))

	out := make([]api.MergedHolding, 0, len(all))
	for _, h := range all {
		if h.Hidden {
			continue
		}
		if assetFilter != "all" && string(h.AssetID) != assetFilter {
			continue
		}
		if currencyFilter != "all" && h.Currency != currencyFilter {
			continue
		}
		if accountFilter != "all" {
			matched := h.AccountID == accountFilter
			if !matched {
				for _, acc := range h.Accounts {
					if acc.AccountID == accountFilter {
						matched = true
						break
					}
				}
			}
			if !matched {
				continue
			}
		}
		if pnlFilter != "all" {
			pnl := domain.ParseDecimal(h.Value).Sub(domain.ParseDecimal(h.Cost))
			if pnlFilter == "profit" && !pnl.IsPositive() {
				continue
			}
			if pnlFilter == "loss" && !pnl.IsNegative() {
				continue
			}
		}
		if tagFilter == "untagged" && len(h.Tags) > 0 {
			continue
		}
		if tagFilter != "all" && tagFilter != "untagged" {
			matched := false
			for _, tg := range h.Tags {
				if tg.ID == tagFilter {
					matched = true
					break
				}
			}
			if !matched {
				continue
			}
		}
		if query != "" {
			var sb strings.Builder
			sb.WriteString(h.Symbol)
			sb.WriteByte(' ')
			sb.WriteString(h.Name)
			for _, acc := range h.Accounts {
				sb.WriteByte(' ')
				sb.WriteString(acc.AccountName)
			}
			for _, tg := range h.Tags {
				sb.WriteByte(' ')
				sb.WriteString(tg.Name)
			}
			if !strings.Contains(strings.ToLower(sb.String()), query) {
				continue
			}
		}
		out = append(out, h)
	}

	sortKey := app.P0.HoldingsSort.Get()
	asc := app.P0.HoldingsSortDir.Get() == "asc"
	applyDir := func(lessDesc bool) bool {
		if asc {
			return !lessDesc
		}
		return lessDesc
	}

	switch sortKey {
	case "value", "value_desc":
		sort.SliceStable(out, func(i, j int) bool {
			return applyDir(domain.ParseDecimal(out[i].Value).GreaterThan(domain.ParseDecimal(out[j].Value)))
		})
	case "pnl", "pnl_desc":
		sort.SliceStable(out, func(i, j int) bool {
			pi := domain.ParseDecimal(out[i].Value).Sub(domain.ParseDecimal(out[i].Cost))
			pj := domain.ParseDecimal(out[j].Value).Sub(domain.ParseDecimal(out[j].Cost))
			return applyDir(pi.GreaterThan(pj))
		})
	case "pnl_pct", "pnl_pct_desc":
		pct := func(h api.MergedHolding) float64 {
			c := domain.ParseDecimal(h.Cost)
			if !c.IsPositive() {
				return 0
			}
			return domain.ParseDecimal(h.Value).Sub(c).Div(c).InexactFloat64()
		}
		sort.SliceStable(out, func(i, j int) bool { return applyDir(pct(out[i]) > pct(out[j])) })
	case "cost":
		sort.SliceStable(out, func(i, j int) bool {
			return applyDir(domain.ParseDecimal(out[i].Cost).GreaterThan(domain.ParseDecimal(out[j].Cost)))
		})
	case "name", "name_asc":
		sort.SliceStable(out, func(i, j int) bool {
			ni := strings.ToLower(out[i].Name + out[i].Symbol)
			nj := strings.ToLower(out[j].Name + out[j].Symbol)
			if asc {
				return ni < nj
			}
			return ni > nj
		})
	case "asset":
		sort.SliceStable(out, func(i, j int) bool {
			if asc {
				return string(out[i].AssetID) < string(out[j].AssetID)
			}
			return string(out[i].AssetID) > string(out[j].AssetID)
		})
	}
	return out
}

func filterPill(label, value string, app *state.AppState) {
	ui.Button(label).Style(
		s.Height(28),
		s.Radius(8),
		s.Padding(0, 10),
		s.FontSize(11),
		s.FontWeight(s.Medium),
		s.Background(func() s.Color {
			if app.HoldingsAssetFilter.Get() == value {
				return theme.ColorPrimaryBg
			}
			return theme.ColorPillBg
		}),
		s.TextColor(func() s.Color {
			if app.HoldingsAssetFilter.Get() == value {
				return theme.ColorWhite
			}
			return theme.ColorTextSecondary
		}),
	).OnClick(func() {
		app.HoldingsAssetFilter.Set(value)
	})
}

func secondaryFilterPill(label, value string, sig *ui.Signal[string]) {
	ui.Button(label).Style(
		s.Height(24),
		s.Radius(7),
		s.Padding(0, 8),
		s.FontSize(11),
		s.FontWeight(s.Medium),
		s.Background(func() s.Color {
			if sig.Get() == value {
				return theme.ColorPrimaryBg
			}
			return theme.ColorPillBg
		}),
		s.TextColor(func() s.Color {
			if sig.Get() == value {
				return theme.ColorWhite
			}
			return theme.ColorTextSecondary
		}),
	).OnClick(func() {
		sig.Set(value)
	})
}

func pnlFilterPill(label, value string, app *state.AppState) {
	secondaryFilterPill(label, value, app.P0.HoldingsPnlFilter)
}

func currencyFilterPill(label, value string, app *state.AppState) {
	secondaryFilterPill(label, value, app.P0.HoldingsCurrencyFilter)
}

func accountFilterPill(label, value string, app *state.AppState) {
	secondaryFilterPill(label, value, app.P0.HoldingsAccountFilter)
}

func tagFilterPill(label, value string, app *state.AppState) {
	ui.Button(label).Style(
		s.Height(24),
		s.Radius(7),
		s.Padding(0, 8),
		s.FontSize(11),
		s.FontWeight(s.Medium),
		s.Background(func() s.Color {
			if app.P0.HoldingsTagFilter.Get() == value {
				return theme.ColorIndigoText
			}
			return theme.ColorPillBg
		}),
		s.TextColor(func() s.Color {
			if app.P0.HoldingsTagFilter.Get() == value {
				return theme.ColorWhite
			}
			return theme.ColorTextSecondary
		}),
	).OnClick(func() {
		app.P0.HoldingsTagFilter.Set(value)
	})
}
