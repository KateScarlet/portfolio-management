package views

import (
	"portfolio-management/client/internal/platform"
	"portfolio-management/client/internal/state"
	"portfolio-management/client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// RootView mounts the top-level state machine: Loading -> Error | SetupWizard | LoginPage | AppShell.
func RootView(app *state.AppState) {
	theme.RegisterFonts()
	uiCtx := ui.Current()
	serverDraft := ui.NewSignal(app.ServerURL.Peek())

	ui.ToastViewport(func(v ui.Element) {
		v.Style(s.AlignSelf(s.Center), s.Margin(16, 0, 0, 0))
	})

	// Trigger initial bootstrap once when the root view mounts.
	if !app.SetupChecked.Get() {
		app.Bootstrap(uiCtx)
	}

	ui.Column().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Background(theme.ColorCanvas),
		theme.FontSans,
	).Children(func() {
		// Loading screen
		ui.Show(func() bool {
			return !app.SetupChecked.Get() || !app.AuthChecked.Get()
		}, func() {
			ui.Column().Style(theme.PageCenterStyle, s.Gap(12)).Children(func() {
				ui.Spinner()
				ui.Text("正在连接服务...").Style(s.FontSize(13), s.TextColor(theme.ColorTextSubtle))
			})
		})

		// Boot connection error
		ui.Show(func() bool {
			return app.SetupChecked.Get() && app.AuthChecked.Get() && app.BootError.Get() != ""
		}, func() {
			ui.Column().Style(theme.PageCenterStyle).Children(func() {
				ui.Column().Style(theme.CardStyle, s.MaxWidth(440), s.Width(s.Fill), s.Padding(28), s.Gap(16)).Children(func() {
					ui.Text("无法连接到后端服务").Style(s.FontSize(16), s.FontWeight(s.Semibold), s.TextColor(theme.ColorTextPrimary))
					ui.Text(app.BootError).Style(s.FontSize(13), s.TextColor(theme.ColorRedText))
					if platform.IsDesktop() {
						ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
							ui.Text("后端服务器地址").Style(theme.LabelStyle)
							ui.TextInput(serverDraft).Placeholder("http://localhost:8080").Style(theme.InputStyle)
						})
					}
					ui.PrimaryButton("重新连接").Style(theme.BtnPrimaryStyle, s.Width(s.Fill)).OnClick(func() {
						if platform.IsDesktop() {
							app.UpdateServerURL(uiCtx, serverDraft.Get())
							return
						}
						app.BootError.Set("")
						app.SetupChecked.Set(false)
						app.AuthChecked.Set(false)
						app.Bootstrap(uiCtx)
					})
				})
			})
		})

		// Setup Wizard
		ui.Show(func() bool {
			return app.SetupChecked.Get() && app.BootError.Get() == "" && app.SetupMode.Get()
		}, func() {
			SetupWizardView(app)
		})

		// Login Page
		ui.Show(func() bool {
			return app.SetupChecked.Get() && app.AuthChecked.Get() && app.BootError.Get() == "" && !app.SetupMode.Get() && app.User.Get() == nil
		}, func() {
			LoginPageView(app)
		})

		// Authenticated App Shell
		ui.Show(func() bool {
			return app.SetupChecked.Get() && app.AuthChecked.Get() && app.BootError.Get() == "" && !app.SetupMode.Get() && app.User.Get() != nil
		}, func() {
			AppShellView(app)
		})
	})
}
