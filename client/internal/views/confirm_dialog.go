package views

import (
	"portfolio-management/client/internal/state"
	"portfolio-management/client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// MountConfirmDialog attaches the global confirmation dialog matching web/src/components/ConfirmDialog.tsx.
func MountConfirmDialog(app *state.AppState) {
	open := ui.NewSignal(false)

	ui.Watch(app.P0.Confirm.Get, func(req, _ *state.ConfirmRequest) {
		open.Set(req != nil)
	})
	ui.Watch(open.Get, func(isOpen, _ bool) {
		if !isOpen && app.P0.Confirm.Peek() != nil {
			app.P0.Confirm.Set(nil)
		}
	})

	ui.Dialog(open, func(panel ui.Element) {
		panel.Style(theme.CardStyle, s.Width(400), s.Padding(24), s.Gap(14))

		ui.Text(func() string {
			if req := app.P0.Confirm.Get(); req != nil {
				return req.Title
			}
			return "确认操作"
		}).Style(s.FontSize(16), s.FontWeight(s.Semibold), s.TextColor(theme.ColorTextPrimary))

		ui.Text(func() string {
			if req := app.P0.Confirm.Get(); req != nil {
				return req.Message
			}
			return ""
		}).Style(s.FontSize(13), s.TextColor(theme.ColorTextSecondary))

		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8), s.Padding(6, 0, 0, 0)).Children(func() {
			ui.Button("取消").Style(theme.BtnGhostStyle).OnClick(func() {
				app.P0.Confirm.Set(nil)
			})
			ui.PrimaryButton(func() string {
				if req := app.P0.Confirm.Get(); req != nil && req.ConfirmText != "" {
					return req.ConfirmText
				}
				return "确认"
			}).Style(
				theme.BtnPrimaryStyle,
				s.Background(func() s.Color {
					if req := app.P0.Confirm.Get(); req != nil && req.Danger {
						return theme.ColorRedFill
					}
					return theme.ColorPrimaryBg
				}),
			).OnClick(func() {
				req := app.P0.Confirm.Get()
				app.P0.Confirm.Set(nil)
				if req != nil && req.OnConfirm != nil {
					req.OnConfirm()
				}
			})
		})
	})
}
