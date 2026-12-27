package views

import (
	"fmt"

	"portfolio-management/client/internal/domain"
	"portfolio-management/client/internal/state"
	"portfolio-management/client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// HistoryCardView renders the daily/manual portfolio snapshots table with manual capture and delete actions.
func HistoryCardView(app *state.AppState) {
	uiCtx := ui.Current()

	ui.Column().Style(theme.CardStyle, s.Width(s.Fill)).Children(func() {
		// Header
		ui.Row().Style(
			s.Width(s.Fill),
			s.Padding(14, 20),
			s.BorderWidth(0, 0, 1, 0),
			s.BorderColor(theme.ColorBorderLight),
			s.Align(s.Center),
			s.Justify(s.SpaceBetween),
			s.Gap(12),
		).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text("历史快照").Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(theme.ColorTextPrimary))
				ui.Text(func() string {
					return fmt.Sprintf("%d 条", len(app.Phase3.Records.Get()))
				}).Style(
					s.FontSize(11),
					s.FontWeight(s.Medium),
					s.TextColor(theme.ColorTextMuted),
					s.Background(theme.ColorPillBg),
					s.Radius(6),
					s.Padding(3, 8),
				)
			})

			ui.PrimaryButton("记录快照").Style(theme.BtnPrimaryStyle, s.Height(32), s.FontSize(12)).OnClick(func() {
				app.CreateSnapshot(uiCtx)
			})
		})

		// Body
		ui.Column().Style(s.Width(s.Fill), s.Padding(12, 20), s.Gap(8)).Children(func() {
			ui.Dynamic(func() {
				recs := app.Phase3.Records.Get()
				if len(recs) == 0 {
					ui.Column().Style(s.Width(s.Fill), s.Padding(28), s.Align(s.Center), s.Gap(6)).Children(func() {
						ui.Text("暂无历史快照").Style(s.FontSize(13), s.TextColor(theme.ColorTextSubtle))
						ui.Text("点击右上角「记录快照」保存当前资产状态").Style(s.FontSize(11), s.TextColor(theme.ColorTextHint))
					})
					return
				}

				limit := min(len(recs), 15)
				for _, r := range recs[:limit] {
					rec := r
					cur := rec.Currency
					if cur == "" {
						cur = app.Settings.Get().DisplayCurrency
					}
					totalD := domain.ParseDecimal(rec.Total)
					principalD := domain.ParseDecimal(rec.Principal)
					pnlD := totalD.Sub(principalD)

					sourceText := "手动"
					if rec.Source == "auto" {
						sourceText = "自动"
					}

					ui.Row().Style(
						s.Width(s.Fill),
						s.Radius(10),
						s.BorderWidth(1),
						s.BorderColor(theme.ColorBorderLight),
						s.Background(theme.ColorSurface),
						s.Padding(10, 14),
						s.Align(s.Center),
						s.Justify(s.SpaceBetween),
						s.Gap(12),
						s.Wrap(true),
					).Children(func() {
						ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
							ui.Text(rec.TimestampString()).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(theme.ColorTextPrimary))
							ui.Text(sourceText).Style(
								s.FontSize(10),
								s.Background(theme.ColorPillBg),
								s.TextColor(theme.ColorTextMuted),
								s.Radius(5),
								s.Padding(2, 6),
							)
						})

						ui.Row().Style(s.Align(s.Center), s.Gap(16), s.Wrap(true)).Children(func() {
							ui.Text("总资产 "+domain.FormatCurrencyDecimal(totalD, cur)).Style(
								s.FontSize(12),
								s.FontWeight(s.Semibold),
								s.TextColor(theme.ColorTextPrimary),
								privacyBlurAttr(app),
							)
							ui.Text("本金 "+domain.FormatCurrencyDecimal(principalD, cur)).Style(
								s.FontSize(12),
								s.TextColor(theme.ColorTextSecondary),
								privacyBlurAttr(app),
							)
							ui.Text(domain.FormatSignedCurrency(pnlD, cur)).Style(
								s.FontSize(12),
								s.FontWeight(s.Medium),
								s.TextColor(profitColor(app, pnlD)),
								privacyBlurAttr(app),
							)
							ui.Button("删除").Style(theme.BtnGhostStyle, s.Height(26), s.FontSize(11), s.TextColor(theme.ColorRedText)).OnClick(func() {
								rid := rec.ID
								ts := rec.TimestampString()
								app.AskConfirm("删除历史快照", "确定要删除 "+ts+" 的快照记录吗？", "删除", true, func() {
									app.DeleteSnapshot(uiCtx, rid)
								})
							})
						})
					})
				}
			})
		})
	})
}
