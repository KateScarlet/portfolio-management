package views

import (
	"context"

	"portfolio-management/client/internal/domain"
	"portfolio-management/client/internal/state"
	"portfolio-management/client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var fundTxTypeLabels = map[string]string{
	"transfer_in":       "入金",
	"transfer_out":      "出金",
	"transfer":          "跨组合转账",
	"convert":           "币种换汇",
	"buy":               "买入扣款",
	"sell":              "卖出回款",
	"dividend_cash":     "现金分红",
	"dividend_reinvest": "红利再投",
}

// MountFundTransactionsModal attaches the fund transaction history dialog.
func MountFundTransactionsModal(app *state.AppState) {
	uiCtx := ui.Current()
	loading := ui.NewSignal(false)

	ui.Watch(app.P0.ShowFundTxModal.Get, func(open, _ bool) {
		if !open {
			return
		}
		p := app.CurrentPortfolio.Peek()
		if p == nil {
			return
		}
		loading.Set(true)
		pid := p.ID
		go func() {
			list, err := app.Client.FetchFundTransactions(context.Background(), pid, 50)
			state.PostUI(uiCtx, func() {
				loading.Set(false)
				if err == nil {
					app.P0.FundTransactions.Set(list)
				}
			})
		}()
	})

	ui.Dialog(app.P0.ShowFundTxModal, func(panel ui.Element) {
		panel.Style(theme.CardStyle, s.Width(600), s.Padding(24), s.Gap(14))

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Text("资金流水明细").Style(s.FontSize(16), s.FontWeight(s.Semibold), s.TextColor(theme.ColorTextPrimary))
			ui.Button("关闭").Style(theme.BtnGhostStyle, s.Height(30)).OnClick(func() {
				app.P0.ShowFundTxModal.Set(false)
			})
		})

		ui.Dynamic(func() {
			list := app.P0.FundTransactions.Get()
			if loading.Get() && len(list) == 0 {
				ui.Row().Style(s.Width(s.Fill), s.Padding(24), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
					ui.Spinner()
					ui.Text("正在加载资金流水...").Style(s.FontSize(12), s.TextColor(theme.ColorTextSubtle))
				})
				return
			}
			if len(list) == 0 {
				ui.Column().Style(s.Width(s.Fill), s.Padding(24), s.Align(s.Center)).Children(func() {
					ui.Text("暂无资金流水记录").Style(s.FontSize(13), s.TextColor(theme.ColorTextSubtle))
				})
				return
			}

			ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
				limit := min(len(list), 20)
				for _, tx := range list[:limit] {
					t := tx
					lbl := fundTxTypeLabels[t.Type]
					if lbl == "" {
						lbl = t.Type
					}
					ui.Row().Style(
						s.Width(s.Fill),
						s.Radius(10),
						s.BorderWidth(1),
						s.BorderColor(theme.ColorBorderLight),
						s.Padding(8, 12),
						s.Align(s.Center),
						s.Justify(s.SpaceBetween),
						s.Gap(10),
						s.Wrap(true),
					).Children(func() {
						ui.Column().Style(s.Gap(2)).Children(func() {
							ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
								ui.Text(lbl).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(theme.ColorTextPrimary))
								ui.Text(t.CreatedAt).Style(s.FontSize(11), s.TextColor(theme.ColorTextSubtle), theme.FontMono)
							})
							if t.Note != "" {
								ui.Text(t.Note).Style(s.FontSize(11), s.TextColor(theme.ColorTextHint))
							}
						})
						ui.Text(domain.FormatCurrency(t.Amount, t.Currency)).Style(
							s.FontSize(13),
							s.FontWeight(s.Semibold),
							s.TextColor(theme.ColorTextPrimary),
							theme.FontMono,
							privacyBlurAttr(app),
						)
					})
				}
			})
		})
	})
}
