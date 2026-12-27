package views

import (
	"context"
	"strings"

	"portfolio-management/client/internal/state"
	"portfolio-management/client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// MountUserManagerModal attaches the admin-only UserManager dialog.
func MountUserManagerModal(app *state.AppState) {
	uiCtx := ui.Current()
	username := ui.NewSignal("")
	password := ui.NewSignal("")
	roleLabel := ui.NewSignal("普通用户")
	loading := ui.NewSignal(false)
	errMsg := ui.NewSignal("")

	reloadUsers := func() {
		go func() {
			list, err := app.Client.ListUsers(context.Background())
			if err == nil {
				state.PostUI(uiCtx, func() {
					app.Phase3.Users.Set(list)
				})
			}
		}()
	}

	ui.Watch(app.Phase3.ShowUserManagerModal.Get, func(open, _ bool) {
		if open {
			errMsg.Set("")
			reloadUsers()
		}
	})

	createUser := func() {
		u := strings.TrimSpace(username.Get())
		p := password.Get()
		if u == "" || len(p) < 6 {
			errMsg.Set("请输入用户名及至少 6 位密码")
			return
		}
		role := "user"
		if roleLabel.Get() == "管理员" {
			role = "admin"
		}
		loading.Set(true)
		errMsg.Set("")
		go func() {
			_, err := app.Client.CreateUser(context.Background(), u, p, role)
			state.PostUI(uiCtx, func() {
				loading.Set(false)
				if err != nil {
					errMsg.Set(err.Error())
					return
				}
				username.Set("")
				password.Set("")
				reloadUsers()
			})
		}()
	}

	ui.Dialog(app.Phase3.ShowUserManagerModal, func(panel ui.Element) {
		panel.Style(theme.CardStyle, s.Width(500), s.Padding(24), s.Gap(14))

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Text("用户管理").Style(s.FontSize(16), s.FontWeight(s.Semibold), s.TextColor(theme.ColorTextPrimary))
			ui.Button("关闭").Style(theme.BtnGhostStyle, s.Height(30)).OnClick(func() {
				app.Phase3.ShowUserManagerModal.Set(false)
			})
		})

		// Users List
		ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			ui.Dynamic(func() {
				me := app.User.Get()
				for _, user := range app.Phase3.Users.Get() {
					u := user
					ui.Row().Style(
						s.Width(s.Fill),
						s.Radius(10),
						s.BorderWidth(1),
						s.BorderColor(theme.ColorBorderLight),
						s.Padding(8, 12),
						s.Align(s.Center),
						s.Justify(s.SpaceBetween),
					).Children(func() {
						ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
							ui.Text(u.Username).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(theme.ColorTextPrimary))
							roleText := "普通用户"
							if u.Role == "admin" {
								roleText = "管理员"
							}
							ui.Text(roleText).Style(s.FontSize(10), s.Background(theme.ColorPillBg), s.TextColor(theme.ColorTextSecondary), s.Radius(5), s.Padding(2, 6))
						})
						if me == nil || me.ID != u.ID {
							ui.Button("删除").Style(theme.BtnGhostStyle, s.Height(26), s.FontSize(11), s.TextColor(theme.ColorRedText)).OnClick(func() {
								uid := u.ID
								go func() {
									if err := app.Client.DeleteUser(context.Background(), uid); err == nil {
										reloadUsers()
									}
								}()
							})
						}
					})
				}
			})
		})

		// Create User Form
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Wrap(true)).Children(func() {
			ui.TextInput(username).Placeholder("用户名").Style(theme.InputStyle, s.Grow(1), s.MinWidth(110))
			ui.TextInput(password).Password(true).Placeholder("密码(≥6位)").Style(theme.InputStyle, s.Grow(1), s.MinWidth(110))
			ui.Select(roleLabel, []string{"普通用户", "管理员"}).Style(s.Width(104), s.Height(40))
			ui.PrimaryButton("创建").Style(theme.BtnPrimaryStyle).Disabled(loading).OnClick(createUser)
		})

		ui.Show(func() bool { return errMsg.Get() != "" }, func() {
			ui.Row().Style(theme.ErrorBannerStyle).Children(func() {
				ui.Text(errMsg).Style(s.FontSize(12), s.TextColor(theme.ColorRedText))
			})
		})
	})
}
