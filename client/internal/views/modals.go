package views

import (
	"context"
	"fmt"
	"strings"
	"time"

	"portfolio-management/client/internal/api"
	"portfolio-management/client/internal/domain"
	"portfolio-management/client/internal/state"
	"portfolio-management/client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var currencyOptions = []string{"CNY", "USD", "HKD", "EUR", "GBP", "JPY"}

var assetLabelToID = map[string]api.AssetID{
	"股票":   api.AssetStocks,
	"债券":   api.AssetBonds,
	"现金":   api.AssetCash,
	"大宗商品": api.AssetCommodities,
	"加密货币": api.AssetCrypto,
	"房地产":  api.AssetRealEstate,
	"其他":   api.AssetOther,
}

var assetLabels = []string{"股票", "债券", "现金", "大宗商品", "加密货币", "房地产", "其他"}

// MountPhase2Modals attaches the Add Holding, Fund Operation, Sell, and Dividend dialogs.
func MountPhase2Modals(app *state.AppState) {
	mountAddHoldingModal(app)
	mountFundOperationModal(app)
	mountSellModal(app)
	mountDividendModal(app)
}

func mountAddHoldingModal(app *state.AppState) {
	uiCtx := ui.Current()
	assetLabel := ui.NewSignal("股票")
	symbol := ui.NewSignal("")
	name := ui.NewSignal("")
	currency := ui.NewSignal("CNY")
	shares := ui.NewSignal("")
	price := ui.NewSignal("")
	fee := ui.NewSignal("0")
	loading := ui.NewSignal(false)
	quoting := ui.NewSignal(false)
	errMsg := ui.NewSignal("")

	fetchQuote := func() {
		sym := strings.TrimSpace(symbol.Get())
		if sym == "" || quoting.Get() {
			return
		}
		quoting.Set(true)
		errMsg.Set("")
		go func() {
			q, err := app.Client.FetchPrice(context.Background(), sym, "")
			state.PostUI(uiCtx, func() {
				quoting.Set(false)
				if err != nil {
					errMsg.Set("获取行情失败：" + err.Error())
					return
				}
				if q.Name != "" && strings.TrimSpace(name.Get()) == "" {
					name.Set(q.Name)
				}
				if q.Price > 0 {
					price.Set(fmt.Sprintf("%.4f", q.Price))
				}
				if q.Currency != "" {
					currency.Set(q.Currency)
				}
			})
		}()
	}

	submit := func() {
		p := app.CurrentPortfolio.Get()
		if p == nil || loading.Get() {
			return
		}
		sh := domain.ParseDecimal(shares.Get())
		pr := domain.ParseDecimal(price.Get())
		if !sh.IsPositive() || !pr.IsPositive() {
			errMsg.Set("请输入大于 0 的份额与单价")
			return
		}
		val := sh.Mul(pr)
		accountID := ""
		if accs := app.Accounts.Get(); len(accs) > 0 {
			accountID = accs[0].ID
			for _, a := range accs {
				if a.IsDefault {
					accountID = a.ID
					break
				}
			}
		}

		loading.Set(true)
		errMsg.Set("")
		req := api.Holding{
			AssetID:   assetLabelToID[assetLabel.Get()],
			Symbol:    strings.TrimSpace(symbol.Get()),
			Name:      strings.TrimSpace(name.Get()),
			Currency:  currency.Get(),
			Shares:    sh.String(),
			Price:     pr.String(),
			CostPrice: pr.String(),
			Value:     val.String(),
			Cost:      val.String(),
			Fee:       domain.SafeNonNegativeDecimal(fee.Get()).String(),
			Date:      time.Now().Format("2006-01-02"),
			AccountID: accountID,
		}
		pid := p.ID
		go func() {
			_, err := app.Client.CreateHolding(context.Background(), pid, req)
			state.PostUI(uiCtx, func() {
				loading.Set(false)
				if err != nil {
					errMsg.Set(err.Error())
					return
				}
				symbol.Set("")
				name.Set("")
				shares.Set("")
				price.Set("")
				fee.Set("0")
				app.ShowAddHoldingModal.Set(false)
				app.LoadPortfolioData(uiCtx, pid)
			})
		}()
	}

	ui.Dialog(app.ShowAddHoldingModal, func(panel ui.Element) {
		panel.Style(theme.CardStyle, s.Width(460), s.Padding(24), s.Gap(14))
		ui.Text("新增持仓").Style(s.FontSize(16), s.FontWeight(s.Semibold), s.TextColor(theme.ColorTextPrimary))

		ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
				ui.Text("资产类别").Style(theme.LabelStyle)
				ui.Select(assetLabel, assetLabels).Style(s.Width(s.Fill), s.Height(38))
			})
			ui.Column().Style(s.Width(110), s.Gap(4)).Children(func() {
				ui.Text("币种").Style(theme.LabelStyle)
				ui.Select(currency, currencyOptions).Style(s.Width(s.Fill), s.Height(38))
			})
		})

		ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
			ui.Text("标的代码（可选，手工资产留空）").Style(theme.LabelStyle)
			ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				ui.TextInput(symbol).Placeholder("如 AAPL / 510300 / BTC").Style(theme.InputStyle, s.Grow(1))
				ui.Button(func() string {
					if quoting.Get() {
						return "查询中..."
					}
					return "查行情"
				}).Style(theme.BtnSecondaryStyle).Disabled(quoting).OnClick(fetchQuote)
			})
		})

		ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
			ui.Text("资产名称").Style(theme.LabelStyle)
			ui.TextInput(name).Placeholder("如 沪深300ETF").Style(theme.InputStyle)
		})

		ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
				ui.Text("份额").Style(theme.LabelStyle)
				ui.TextInput(shares).Placeholder("100").Style(theme.InputStyle)
			})
			ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
				ui.Text("单价").Style(theme.LabelStyle)
				ui.TextInput(price).Placeholder("4.25").Style(theme.InputStyle)
			})
			ui.Column().Style(s.Width(96), s.Gap(4)).Children(func() {
				ui.Text("手续费").Style(theme.LabelStyle)
				ui.TextInput(fee).Placeholder("0").Style(theme.InputStyle)
			})
		})

		ui.Show(func() bool { return errMsg.Get() != "" }, func() {
			ui.Row().Style(theme.ErrorBannerStyle).Children(func() {
				ui.Text(errMsg).Style(s.FontSize(12), s.TextColor(theme.ColorRedText))
			})
		})

		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8), s.Padding(8, 0, 0, 0)).Children(func() {
			ui.Button("取消").Style(theme.BtnGhostStyle).OnClick(func() {
				app.ShowAddHoldingModal.Set(false)
			})
			ui.PrimaryButton(func() string {
				if loading.Get() {
					return "保存中..."
				}
				return "确认添加"
			}).Style(theme.BtnPrimaryStyle).Disabled(loading).OnClick(submit)
		})
	})
}

func mountFundOperationModal(app *state.AppState) {
	uiCtx := ui.Current()
	open := ui.NewSignal(false)
	currency := ui.NewSignal("CNY")
	toCurrency := ui.NewSignal("USD")
	amount := ui.NewSignal("")
	toAmount := ui.NewSignal("")
	rate := ui.NewSignal("1")
	note := ui.NewSignal("")
	loading := ui.NewSignal(false)
	errMsg := ui.NewSignal("")

	ui.Watch(app.FundModalOp.Get, func(op, _ string) {
		if op != "" {
			errMsg.Set("")
			amount.Set("")
			toAmount.Set("")
			note.Set("")
			open.Set(true)
		} else {
			open.Set(false)
		}
	})
	ui.Watch(open.Get, func(isOpen, _ bool) {
		if !isOpen && app.FundModalOp.Peek() != "" {
			app.FundModalOp.Set("")
		}
	})

	submit := func() {
		p := app.CurrentPortfolio.Get()
		if p == nil || loading.Get() {
			return
		}
		amt := domain.ParseDecimal(amount.Get())
		if !amt.IsPositive() {
			errMsg.Set("请输入大于 0 的金额")
			return
		}
		loading.Set(true)
		errMsg.Set("")
		op := app.FundModalOp.Get()
		pid := p.ID
		cur := currency.Get()
		toCur := toCurrency.Get()
		toAmt := toAmount.Get()
		r := rate.Get()
		n := strings.TrimSpace(note.Get())

		go func() {
			var err error
			ctx := context.Background()
			switch op {
			case "transfer_in":
				err = app.Client.TransferInFunds(ctx, pid, cur, amt.String(), n)
			case "transfer_out":
				err = app.Client.TransferOutFunds(ctx, pid, cur, amt.String(), n)
			case "convert":
				err = app.Client.ConvertCurrency(ctx, pid, cur, toCur, amt.String(), toAmt, r)
			case "transfer":
				targetID := ""
				for _, pf := range app.Portfolios.Get() {
					if pf.ID != pid {
						targetID = pf.ID
						break
					}
				}
				if targetID == "" {
					err = fmt.Errorf("暂无其他可转入的投资组合")
				} else {
					err = app.Client.TransferBetweenFunds(ctx, pid, cur, amt.String(), targetID, n)
				}
			}
			state.PostUI(uiCtx, func() {
				loading.Set(false)
				if err != nil {
					errMsg.Set(err.Error())
					return
				}
				app.FundModalOp.Set("")
				app.LoadPortfolioData(uiCtx, pid)
			})
		}()
	}

	ui.Dialog(open, func(panel ui.Element) {
		panel.Style(theme.CardStyle, s.Width(420), s.Padding(24), s.Gap(14))
		ui.Text(func() string {
			switch app.FundModalOp.Get() {
			case "transfer_in":
				return "资金入金"
			case "transfer_out":
				return "资金出金"
			case "transfer":
				return "跨组合转账"
			case "convert":
				return "币种换汇"
			default:
				return "资金操作"
			}
		}).Style(s.FontSize(16), s.FontWeight(s.Semibold), s.TextColor(theme.ColorTextPrimary))

		ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
			ui.Column().Style(s.Width(110), s.Gap(4)).Children(func() {
				ui.Text("币种").Style(theme.LabelStyle)
				ui.Select(currency, currencyOptions).Style(s.Width(s.Fill), s.Height(38))
			})
			ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
				ui.Text("金额").Style(theme.LabelStyle)
				ui.TextInput(amount).Placeholder("0.00").OnSubmit(submit).Style(theme.InputStyle)
			})
		})

		ui.Show(func() bool { return app.FundModalOp.Get() == "convert" }, func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
				ui.Column().Style(s.Width(110), s.Gap(4)).Children(func() {
					ui.Text("目标币种").Style(theme.LabelStyle)
					ui.Select(toCurrency, currencyOptions).Style(s.Width(s.Fill), s.Height(38))
				})
				ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
					ui.Text("兑换后金额").Style(theme.LabelStyle)
					ui.TextInput(toAmount).Placeholder("0.00").Style(theme.InputStyle)
				})
				ui.Column().Style(s.Width(90), s.Gap(4)).Children(func() {
					ui.Text("汇率").Style(theme.LabelStyle)
					ui.TextInput(rate).Placeholder("1").Style(theme.InputStyle)
				})
			})
		})

		ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
			ui.Text("备注（可选）").Style(theme.LabelStyle)
			ui.TextInput(note).Placeholder("如：每月定投入金").Style(theme.InputStyle)
		})

		ui.Show(func() bool { return errMsg.Get() != "" }, func() {
			ui.Row().Style(theme.ErrorBannerStyle).Children(func() {
				ui.Text(errMsg).Style(s.FontSize(12), s.TextColor(theme.ColorRedText))
			})
		})

		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).Children(func() {
			ui.Button("取消").Style(theme.BtnGhostStyle).OnClick(func() {
				app.FundModalOp.Set("")
			})
			ui.PrimaryButton(func() string {
				if loading.Get() {
					return "提交中..."
				}
				return "确认"
			}).Style(theme.BtnPrimaryStyle).Disabled(loading).OnClick(submit)
		})
	})
}

func mountSellModal(app *state.AppState) {
	uiCtx := ui.Current()
	open := ui.NewSignal(false)
	shares := ui.NewSignal("")
	price := ui.NewSignal("")
	fee := ui.NewSignal("0")
	loading := ui.NewSignal(false)
	errMsg := ui.NewSignal("")

	ui.Watch(app.SellTarget.Get, func(h, _ *api.MergedHolding) {
		if h != nil {
			shares.Set(h.Shares)
			price.Set(h.Price)
			fee.Set("0")
			errMsg.Set("")
			open.Set(true)
		} else {
			open.Set(false)
		}
	})
	ui.Watch(open.Get, func(isOpen, _ bool) {
		if !isOpen && app.SellTarget.Peek() != nil {
			app.SellTarget.Set(nil)
		}
	})

	submit := func() {
		p := app.CurrentPortfolio.Get()
		h := app.SellTarget.Get()
		if p == nil || h == nil || loading.Get() {
			return
		}
		sh := domain.ParseDecimal(shares.Get())
		pr := domain.ParseDecimal(price.Get())
		if !sh.IsPositive() || !pr.IsPositive() {
			errMsg.Set("请输入有效的卖出份额与价格")
			return
		}
		loading.Set(true)
		errMsg.Set("")
		req := api.SellHoldingRequest{
			Shares: sh.String(),
			Price:  pr.String(),
			Fee:    domain.SafeNonNegativeDecimal(fee.Get()).String(),
			Value:  sh.Mul(pr).String(),
			Date:   time.Now().Format("2006-01-02"),
		}
		pid, hid := p.ID, h.ID
		go func() {
			_, err := app.Client.SellHolding(context.Background(), pid, hid, req)
			state.PostUI(uiCtx, func() {
				loading.Set(false)
				if err != nil {
					errMsg.Set(err.Error())
					return
				}
				app.SellTarget.Set(nil)
				app.LoadPortfolioData(uiCtx, pid)
			})
		}()
	}

	ui.Dialog(open, func(panel ui.Element) {
		panel.Style(theme.CardStyle, s.Width(420), s.Padding(24), s.Gap(14))
		ui.Text(func() string {
			if h := app.SellTarget.Get(); h != nil {
				return "卖出 · " + h.Name
			}
			return "卖出持仓"
		}).Style(s.FontSize(16), s.FontWeight(s.Semibold), s.TextColor(theme.ColorTextPrimary))

		ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
				ui.Text("卖出份额").Style(theme.LabelStyle)
				ui.TextInput(shares).Style(theme.InputStyle)
			})
			ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
				ui.Text("卖出单价").Style(theme.LabelStyle)
				ui.TextInput(price).Style(theme.InputStyle)
			})
		})

		ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
			ui.Text("手续费").Style(theme.LabelStyle)
			ui.TextInput(fee).Style(theme.InputStyle)
		})

		ui.Show(func() bool { return errMsg.Get() != "" }, func() {
			ui.Row().Style(theme.ErrorBannerStyle).Children(func() {
				ui.Text(errMsg).Style(s.FontSize(12), s.TextColor(theme.ColorRedText))
			})
		})

		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).Children(func() {
			ui.Button("取消").Style(theme.BtnGhostStyle).OnClick(func() { app.SellTarget.Set(nil) })
			ui.PrimaryButton(func() string {
				if loading.Get() {
					return "提交中..."
				}
				return "确认卖出"
			}).Style(theme.BtnPrimaryStyle).Disabled(loading).OnClick(submit)
		})
	})
}

func mountDividendModal(app *state.AppState) {
	uiCtx := ui.Current()
	open := ui.NewSignal(false)
	divType := ui.NewSignal("现金分红")
	gross := ui.NewSignal("")
	tax := ui.NewSignal("0")
	reinvestPrice := ui.NewSignal("")
	note := ui.NewSignal("")
	loading := ui.NewSignal(false)
	errMsg := ui.NewSignal("")

	ui.Watch(app.DividendTarget.Get, func(h, _ *api.MergedHolding) {
		if h != nil {
			gross.Set("")
			tax.Set("0")
			reinvestPrice.Set(h.Price)
			note.Set("")
			errMsg.Set("")
			open.Set(true)
		} else {
			open.Set(false)
		}
	})
	ui.Watch(open.Get, func(isOpen, _ bool) {
		if !isOpen && app.DividendTarget.Peek() != nil {
			app.DividendTarget.Set(nil)
		}
	})

	submit := func() {
		p := app.CurrentPortfolio.Get()
		h := app.DividendTarget.Get()
		if p == nil || h == nil || loading.Get() {
			return
		}
		g := domain.ParseDecimal(gross.Get())
		if !g.IsPositive() {
			errMsg.Set("请输入大于 0 的税前分红金额")
			return
		}
		t := "cash"
		if divType.Get() == "红利再投" {
			t = "reinvest"
		}
		loading.Set(true)
		errMsg.Set("")
		req := api.RecordDividendRequest{
			HoldingID:         h.ID,
			GrossAmount:       g.String(),
			TaxAmount:         domain.SafeNonNegativeDecimal(tax.Get()).String(),
			Type:              t,
			PaymentDate:       time.Now().Format("2006-01-02"),
			ReinvestmentPrice: reinvestPrice.Get(),
			Note:              strings.TrimSpace(note.Get()),
		}
		pid := p.ID
		go func() {
			_, err := app.Client.RecordDividend(context.Background(), pid, req)
			state.PostUI(uiCtx, func() {
				loading.Set(false)
				if err != nil {
					errMsg.Set(err.Error())
					return
				}
				app.DividendTarget.Set(nil)
				app.LoadPortfolioData(uiCtx, pid)
			})
		}()
	}

	ui.Dialog(open, func(panel ui.Element) {
		panel.Style(theme.CardStyle, s.Width(420), s.Padding(24), s.Gap(14))
		ui.Text(func() string {
			if h := app.DividendTarget.Get(); h != nil {
				return "记录分红 · " + h.Name
			}
			return "记录分红"
		}).Style(s.FontSize(16), s.FontWeight(s.Semibold), s.TextColor(theme.ColorTextPrimary))

		ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
			ui.Text("分红方式").Style(theme.LabelStyle)
			ui.Select(divType, []string{"现金分红", "红利再投"}).Style(s.Width(s.Fill), s.Height(38))
		})

		ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
				ui.Text("税前金额").Style(theme.LabelStyle)
				ui.TextInput(gross).Placeholder("0.00").Style(theme.InputStyle)
			})
			ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
				ui.Text("红利税").Style(theme.LabelStyle)
				ui.TextInput(tax).Placeholder("0").Style(theme.InputStyle)
			})
		})

		ui.Show(func() bool { return divType.Get() == "红利再投" }, func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
				ui.Text("再投资单价").Style(theme.LabelStyle)
				ui.TextInput(reinvestPrice).Style(theme.InputStyle)
			})
		})

		ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
			ui.Text("备注（可选）").Style(theme.LabelStyle)
			ui.TextInput(note).Placeholder("如：2026 Q4 季度分红").Style(theme.InputStyle)
		})

		ui.Show(func() bool { return errMsg.Get() != "" }, func() {
			ui.Row().Style(theme.ErrorBannerStyle).Children(func() {
				ui.Text(errMsg).Style(s.FontSize(12), s.TextColor(theme.ColorRedText))
			})
		})

		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).Children(func() {
			ui.Button("取消").Style(theme.BtnGhostStyle).OnClick(func() { app.DividendTarget.Set(nil) })
			ui.PrimaryButton(func() string {
				if loading.Get() {
					return "保存中..."
				}
				return "确认记录"
			}).Style(theme.BtnPrimaryStyle).Disabled(loading).OnClick(submit)
		})
	})
}
