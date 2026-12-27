package views

import (
	"context"
	"strings"
	"time"

	"portfolio-management/client/internal/api"
	"portfolio-management/client/internal/domain"
	"portfolio-management/client/internal/state"
	"portfolio-management/client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// MountHoldingsAdvancedModals attaches BuyModal, EditCostModal, MoveHoldingModal, and ValuationModal.
func MountHoldingsAdvancedModals(app *state.AppState) {
	mountBuyModal(app)
	mountEditCostModal(app)
	mountMoveHoldingModal(app)
	mountValuationModal(app)
}

func mountBuyModal(app *state.AppState) {
	uiCtx := ui.Current()
	open := ui.NewSignal(false)
	shares := ui.NewSignal("")
	price := ui.NewSignal("")
	fee := ui.NewSignal("0")
	date := ui.NewSignal("")
	busy := ui.NewSignal(false)
	errMsg := ui.NewSignal("")

	ui.Watch(app.P0.BuyTarget.Get, func(h, _ *api.MergedHolding) {
		if h != nil {
			shares.Set("")
			price.Set(h.Price)
			fee.Set("0")
			date.Set(time.Now().Format("2006-01-02"))
			errMsg.Set("")
			open.Set(true)
		} else {
			open.Set(false)
		}
	})
	ui.Watch(open.Get, func(isOpen, _ bool) {
		if !isOpen && app.P0.BuyTarget.Peek() != nil {
			app.P0.BuyTarget.Set(nil)
		}
	})

	submit := func() {
		p := app.CurrentPortfolio.Get()
		h := app.P0.BuyTarget.Get()
		if p == nil || h == nil || busy.Get() {
			return
		}
		sh := domain.ParseDecimal(shares.Get())
		pr := domain.ParseDecimal(price.Get())
		if !sh.IsPositive() || !pr.IsPositive() {
			errMsg.Set("请输入大于 0 的买入份额与单价")
			return
		}
		val := sh.Mul(pr)
		busy.Set(true)
		errMsg.Set("")
		pid := p.ID
		req := api.Holding{
			AssetID:   h.AssetID,
			Symbol:    h.Symbol,
			Name:      h.Name,
			Market:    h.Market,
			Currency:  h.Currency,
			Shares:    sh.String(),
			Price:     pr.String(),
			CostPrice: pr.String(),
			Value:     val.String(),
			Cost:      val.String(),
			Fee:       domain.SafeNonNegativeDecimal(fee.Get()).String(),
			Date:      strings.TrimSpace(date.Get()),
			AccountID: h.AccountID,
		}
		go func() {
			_, err := app.Client.CreateHolding(context.Background(), pid, req)
			state.PostUI(uiCtx, func() {
				busy.Set(false)
				if err != nil {
					errMsg.Set(err.Error())
					return
				}
				app.P0.BuyTarget.Set(nil)
				app.LoadPortfolioData(uiCtx, pid)
			})
		}()
	}

	ui.Dialog(open, func(panel ui.Element) {
		panel.Style(theme.CardStyle, s.Width(420), s.Padding(24), s.Gap(14))
		ui.Text(func() string {
			if h := app.P0.BuyTarget.Get(); h != nil {
				return "加仓买入 · " + h.Name
			}
			return "加仓买入"
		}).Style(s.FontSize(16), s.FontWeight(s.Semibold), s.TextColor(theme.ColorTextPrimary))

		ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
				ui.Text("买入份额").Style(theme.LabelStyle)
				ui.TextInput(shares).Placeholder("0").Style(theme.InputStyle)
			})
			ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
				ui.Text("买入单价").Style(theme.LabelStyle)
				ui.TextInput(price).Style(theme.InputStyle)
			})
		})

		ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
				ui.Text("手续费").Style(theme.LabelStyle)
				ui.TextInput(fee).Style(theme.InputStyle)
			})
			ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
				ui.Text("交易日期").Style(theme.LabelStyle)
				ui.TextInput(date).Placeholder("YYYY-MM-DD").Style(theme.InputStyle)
			})
		})

		ui.Show(func() bool { return errMsg.Get() != "" }, func() {
			ui.Row().Style(theme.ErrorBannerStyle).Children(func() {
				ui.Text(errMsg).Style(s.FontSize(12), s.TextColor(theme.ColorRedText))
			})
		})

		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).Children(func() {
			ui.Button("取消").Style(theme.BtnGhostStyle).OnClick(func() { app.P0.BuyTarget.Set(nil) })
			ui.PrimaryButton("确认买入").Style(theme.BtnPrimaryStyle).Disabled(busy).OnClick(submit)
		})
	})
}

func mountEditCostModal(app *state.AppState) {
	uiCtx := ui.Current()
	open := ui.NewSignal(false)
	cost := ui.NewSignal("")
	costPrice := ui.NewSignal("")
	busy := ui.NewSignal(false)
	errMsg := ui.NewSignal("")

	ui.Watch(app.P0.EditCostTarget.Get, func(h, _ *api.MergedHolding) {
		if h != nil {
			cost.Set(h.Cost)
			costPrice.Set(h.CostPrice)
			errMsg.Set("")
			open.Set(true)
		} else {
			open.Set(false)
		}
	})
	ui.Watch(open.Get, func(isOpen, _ bool) {
		if !isOpen && app.P0.EditCostTarget.Peek() != nil {
			app.P0.EditCostTarget.Set(nil)
		}
	})

	submit := func() {
		p := app.CurrentPortfolio.Get()
		h := app.P0.EditCostTarget.Get()
		if p == nil || h == nil || busy.Get() {
			return
		}
		updates := map[string]any{}
		if v := strings.TrimSpace(cost.Get()); v != "" {
			updates["cost"] = v
		}
		if v := strings.TrimSpace(costPrice.Get()); v != "" {
			updates["costPrice"] = v
		}
		if len(updates) == 0 {
			errMsg.Set("请填写总成本或成本均价")
			return
		}
		busy.Set(true)
		errMsg.Set("")
		pid, hid := p.ID, h.ID
		go func() {
			_, err := app.Client.UpdateHolding(context.Background(), pid, hid, updates)
			state.PostUI(uiCtx, func() {
				busy.Set(false)
				if err != nil {
					errMsg.Set(err.Error())
					return
				}
				app.P0.EditCostTarget.Set(nil)
				app.LoadPortfolioData(uiCtx, pid)
			})
		}()
	}

	ui.Dialog(open, func(panel ui.Element) {
		panel.Style(theme.CardStyle, s.Width(400), s.Padding(24), s.Gap(14))
		ui.Text(func() string {
			if h := app.P0.EditCostTarget.Get(); h != nil {
				return "编辑成本 · " + h.Name
			}
			return "编辑成本"
		}).Style(s.FontSize(16), s.FontWeight(s.Semibold), s.TextColor(theme.ColorTextPrimary))

		ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
			ui.Text("总投入成本").Style(theme.LabelStyle)
			ui.TextInput(cost).Style(theme.InputStyle)
		})
		ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
			ui.Text("成本均价（可选）").Style(theme.LabelStyle)
			ui.TextInput(costPrice).Style(theme.InputStyle)
		})

		ui.Show(func() bool { return errMsg.Get() != "" }, func() {
			ui.Row().Style(theme.ErrorBannerStyle).Children(func() {
				ui.Text(errMsg).Style(s.FontSize(12), s.TextColor(theme.ColorRedText))
			})
		})

		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).Children(func() {
			ui.Button("取消").Style(theme.BtnGhostStyle).OnClick(func() { app.P0.EditCostTarget.Set(nil) })
			ui.PrimaryButton("保存成本").Style(theme.BtnPrimaryStyle).Disabled(busy).OnClick(submit)
		})
	})
}

func mountMoveHoldingModal(app *state.AppState) {
	uiCtx := ui.Current()
	open := ui.NewSignal(false)
	targetName := ui.NewSignal("")
	busy := ui.NewSignal(false)
	errMsg := ui.NewSignal("")

	ui.Watch(app.P0.MoveTarget.Get, func(h, _ *api.MergedHolding) {
		if h != nil {
			errMsg.Set("")
			curP := app.CurrentPortfolio.Peek()
			targetName.Set("")
			for _, pf := range app.Portfolios.Peek() {
				if curP == nil || pf.ID != curP.ID {
					targetName.Set(pf.Name)
					break
				}
			}
			open.Set(true)
		} else {
			open.Set(false)
		}
	})
	ui.Watch(open.Get, func(isOpen, _ bool) {
		if !isOpen && app.P0.MoveTarget.Peek() != nil {
			app.P0.MoveTarget.Set(nil)
		}
	})

	submit := func() {
		p := app.CurrentPortfolio.Get()
		h := app.P0.MoveTarget.Get()
		if p == nil || h == nil || busy.Get() {
			return
		}
		targetID := ""
		for _, pf := range app.Portfolios.Get() {
			if pf.Name == targetName.Get() && pf.ID != p.ID {
				targetID = pf.ID
				break
			}
		}
		if targetID == "" {
			errMsg.Set("请选择目标投资组合")
			return
		}
		busy.Set(true)
		errMsg.Set("")
		pid, hid := p.ID, h.ID
		go func() {
			_, err := app.Client.UpdateHolding(context.Background(), pid, hid, map[string]any{
				"portfolioId": targetID,
			})
			state.PostUI(uiCtx, func() {
				busy.Set(false)
				if err != nil {
					errMsg.Set(err.Error())
					return
				}
				app.P0.MoveTarget.Set(nil)
				app.LoadPortfolioData(uiCtx, pid)
			})
		}()
	}

	ui.Dialog(open, func(panel ui.Element) {
		panel.Style(theme.CardStyle, s.Width(400), s.Padding(24), s.Gap(14))
		ui.Text(func() string {
			if h := app.P0.MoveTarget.Get(); h != nil {
				return "移动持仓 · " + h.Name
			}
			return "移动持仓"
		}).Style(s.FontSize(16), s.FontWeight(s.Semibold), s.TextColor(theme.ColorTextPrimary))

		ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
			ui.Text("目标投资组合").Style(theme.LabelStyle)
			ui.Select(targetName, func() []string {
				curP := app.CurrentPortfolio.Get()
				var names []string
				for _, pf := range app.Portfolios.Get() {
					if curP == nil || pf.ID != curP.ID {
						names = append(names, pf.Name)
					}
				}
				return names
			}).Style(s.Width(s.Fill), s.Height(38))
		})

		ui.Show(func() bool { return errMsg.Get() != "" }, func() {
			ui.Row().Style(theme.ErrorBannerStyle).Children(func() {
				ui.Text(errMsg).Style(s.FontSize(12), s.TextColor(theme.ColorRedText))
			})
		})

		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).Children(func() {
			ui.Button("取消").Style(theme.BtnGhostStyle).OnClick(func() { app.P0.MoveTarget.Set(nil) })
			ui.PrimaryButton("确认移动").Style(theme.BtnPrimaryStyle).Disabled(busy).OnClick(submit)
		})
	})
}

func mountValuationModal(app *state.AppState) {
	uiCtx := ui.Current()
	open := ui.NewSignal(false)
	newValue := ui.NewSignal("")
	busy := ui.NewSignal(false)
	errMsg := ui.NewSignal("")

	ui.Watch(app.P0.ValuationTarget.Get, func(h, _ *api.MergedHolding) {
		if h != nil {
			newValue.Set(h.Value)
			errMsg.Set("")
			open.Set(true)
		} else {
			open.Set(false)
		}
	})
	ui.Watch(open.Get, func(isOpen, _ bool) {
		if !isOpen && app.P0.ValuationTarget.Peek() != nil {
			app.P0.ValuationTarget.Set(nil)
		}
	})

	submit := func() {
		p := app.CurrentPortfolio.Get()
		h := app.P0.ValuationTarget.Get()
		if p == nil || h == nil || busy.Get() {
			return
		}
		v := domain.ParseDecimal(newValue.Get())
		if v.IsNegative() {
			errMsg.Set("请输入非负估值金额")
			return
		}
		busy.Set(true)
		errMsg.Set("")
		pid, hid := p.ID, h.ID
		go func() {
			_, err := app.Client.UpdateHolding(context.Background(), pid, hid, map[string]any{
				"value": v.String(),
			})
			state.PostUI(uiCtx, func() {
				busy.Set(false)
				if err != nil {
					errMsg.Set(err.Error())
					return
				}
				app.P0.ValuationTarget.Set(nil)
				app.LoadPortfolioData(uiCtx, pid)
			})
		}()
	}

	ui.Dialog(open, func(panel ui.Element) {
		panel.Style(theme.CardStyle, s.Width(400), s.Padding(24), s.Gap(14))
		ui.Text(func() string {
			if h := app.P0.ValuationTarget.Get(); h != nil {
				return "调整估值 · " + h.Name
			}
			return "调整手工资产估值"
		}).Style(s.FontSize(16), s.FontWeight(s.Semibold), s.TextColor(theme.ColorTextPrimary))

		ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
			ui.Text("最新总估值").Style(theme.LabelStyle)
			ui.TextInput(newValue).OnSubmit(submit).Style(theme.InputStyle)
		})

		ui.Show(func() bool { return errMsg.Get() != "" }, func() {
			ui.Row().Style(theme.ErrorBannerStyle).Children(func() {
				ui.Text(errMsg).Style(s.FontSize(12), s.TextColor(theme.ColorRedText))
			})
		})

		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).Children(func() {
			ui.Button("取消").Style(theme.BtnGhostStyle).OnClick(func() { app.P0.ValuationTarget.Set(nil) })
			ui.PrimaryButton("更新估值").Style(theme.BtnPrimaryStyle).Disabled(busy).OnClick(submit)
		})
	})
}
