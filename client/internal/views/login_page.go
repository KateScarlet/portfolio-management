package views

import (
	"context"
	"strings"

	"portfolio-management/client/internal/platform"
	"portfolio-management/client/internal/state"
	"portfolio-management/client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// LoginPageView renders the login card matching web/src/components/LoginPage.tsx.
func LoginPageView(app *state.AppState) {
	uiCtx := ui.Current()

	username := ui.NewSignal("")
	password := ui.NewSignal("")
	loading := ui.NewSignal(false)
	errMsg := ui.NewSignal("")
	oidcEnabled := ui.NewSignal(false)
	webauthnEnabled := ui.NewSignal(false)

	// Probe OIDC and WebAuthn feature flags on mount.
	go func() {
		ctx := context.Background()
		if st, err := app.Client.FetchOIDCStatus(ctx); err == nil && st.Enabled {
			state.PostUI(uiCtx, func() { oidcEnabled.Set(true) })
		}
		if st, err := app.Client.FetchWebAuthnStatus(ctx); err == nil && st.Enabled {
			state.PostUI(uiCtx, func() { webauthnEnabled.Set(true) })
		}
	}()

	handleLogin := func() {
		if loading.Get() {
			return
		}
		u := strings.TrimSpace(username.Get())
		p := password.Get()
		if u == "" || p == "" {
			errMsg.Set("请输入用户名和密码")
			return
		}
		loading.Set(true)
		errMsg.Set("")

		go func() {
			_, err := app.Client.Login(context.Background(), u, p)
			state.PostUI(uiCtx, func() {
				loading.Set(false)
				if err != nil {
					errMsg.Set(err.Error())
					return
				}
				app.OnLoginSuccess(uiCtx)
			})
		}()
	}

	handlePasskeyLogin := func() {
		if loading.Get() {
			return
		}
		loading.Set(true)
		errMsg.Set("")

		go func() {
			ctx := context.Background()
			opts, err := app.Client.WebAuthnLoginStart(ctx)
			if err != nil {
				state.PostUI(uiCtx, func() {
					loading.Set(false)
					errMsg.Set(err.Error())
				})
				return
			}
			assertion, err := platform.AuthenticatePasskey(ctx, opts)
			if err != nil {
				state.PostUI(uiCtx, func() {
					loading.Set(false)
					errMsg.Set(err.Error())
				})
				return
			}
			if _, err := app.Client.WebAuthnLoginFinish(ctx, assertion); err != nil {
				state.PostUI(uiCtx, func() {
					loading.Set(false)
					errMsg.Set(err.Error())
				})
				return
			}
			state.PostUI(uiCtx, func() {
				loading.Set(false)
				app.OnLoginSuccess(uiCtx)
			})
		}()
	}

	showPasskey := ui.NewMemo(func() bool {
		return webauthnEnabled.Get() && platform.IsWebAuthnSupported()
	})
	showDivider := ui.NewMemo(func() bool {
		return oidcEnabled.Get() || showPasskey.Get()
	})

	ui.Column().Style(theme.PageCenterStyle).Children(func() {
		ui.Column().Style(
			theme.CardStyle,
			s.Width(s.Fill),
			s.MaxWidth(400),
			s.Padding(32),
			s.Gap(20),
		).Children(func() {
			// Brand Header
			ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
				if logo := theme.LogoSVG(); logo != nil {
					ui.Image(logo).Style(s.Width(36), s.Height(36))
				}
				ui.Column().Style(s.Gap(2)).Children(func() {
					ui.Text("投资组合管理").Style(
						s.FontSize(18),
						s.FontWeight(s.Semibold),
						s.TextColor(theme.ColorTextPrimary),
					)
					ui.Text("请登录以继续管理资产").Style(
						s.FontSize(12),
						s.TextColor(theme.ColorTextSubtle),
					)
				})
			})

			// Form
			ui.Column().Style(s.Width(s.Fill), s.Gap(14)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					ui.Text("用户名").Style(theme.LabelStyle)
					ui.TextInput(username).
						Placeholder("请输入用户名").
						Style(theme.InputStyle)
				})

				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					ui.Text("密码").Style(theme.LabelStyle)
					ui.TextInput(password).
						Password(true).
						Placeholder("请输入密码").
						OnSubmit(handleLogin).
						Style(theme.InputStyle)
				})

				ui.Show(func() bool { return errMsg.Get() != "" }, func() {
					ui.Row().Style(theme.ErrorBannerStyle).Children(func() {
						ui.Text(errMsg).Style(s.FontSize(12), s.TextColor(theme.ColorRedText))
					})
				})

				ui.PrimaryButton(func() string {
					if loading.Get() {
						return "登录中..."
					}
					return "登录"
				}).
					Style(theme.BtnPrimaryStyle, s.Width(s.Fill)).
					Disabled(loading).
					OnClick(handleLogin)

				ui.Show(showDivider, func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Padding(4, 0)).Children(func() {
						ui.Row().Style(s.Height(1), s.Grow(1), s.Background(theme.ColorBorderLight))
						ui.Text("或使用其他方式").Style(s.FontSize(11), s.TextColor(theme.ColorTextHint))
						ui.Row().Style(s.Height(1), s.Grow(1), s.Background(theme.ColorBorderLight))
					})
				})

				ui.Show(showPasskey, func() {
					ui.Button("Passkey 登录").
						Style(theme.BtnSecondaryStyle, s.Width(s.Fill)).
						Disabled(loading).
						OnClick(handlePasskeyLogin)
				})

				ui.Show(oidcEnabled, func() {
					ui.Button("SSO 登录").
						Style(theme.BtnSecondaryStyle, s.Width(s.Fill)).
						Disabled(loading).
						OnClick(func() {
							platform.NavigateOIDC(app.Client.BaseURL())
						})
				})

				if platform.IsDesktop() {
					serverDraft := ui.NewSignal(app.ServerURL.Peek())
					ui.Column().Style(
						s.Width(s.Fill),
						s.Padding(12, 0, 0, 0),
						s.BorderWidth(1, 0, 0, 0),
						s.BorderColor(theme.ColorBorderLight),
						s.Gap(6),
					).Children(func() {
						ui.Text("后端服务器地址").Style(s.FontSize(11), s.TextColor(theme.ColorTextSubtle))
						ui.Row().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
							ui.TextInput(serverDraft).Placeholder("http://localhost:8080").Style(theme.InputStyle, s.Grow(1), s.Height(34))
							ui.Button("切换").Style(theme.BtnSecondaryStyle, s.Height(34), s.FontSize(12)).OnClick(func() {
								app.UpdateServerURL(uiCtx, serverDraft.Get())
							})
						})
					})
				}
			})
		})
	})
}
