package views

import (
	"context"
	"strconv"
	"strings"

	"portfolio-management/client/internal/api"
	"portfolio-management/client/internal/state"
	"portfolio-management/client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var setupStepLabels = []string{"数据库", "连接", "管理员"}

var sslModeLabels = []string{
	"关闭（本机或可信内网）",
	"优先使用 SSL",
	"必须使用 SSL",
	"SSL 并验证证书与主机名",
}

var sslModeValues = map[string]string{
	"关闭（本机或可信内网）":  "disable",
	"优先使用 SSL":     "prefer",
	"必须使用 SSL":     "require",
	"SSL 并验证证书与主机名": "verify-full",
}

// SetupWizardView renders the 3-step initial configuration flow matching web/src/components/SetupWizard.tsx.
func SetupWizardView(app *state.AppState) {
	uiCtx := ui.Current()

	step := ui.NewSignal(0)
	dbHost := ui.NewSignal("localhost")
	dbPort := ui.NewSignal("5432")
	dbName := ui.NewSignal("portfolio")
	dbUser := ui.NewSignal("postgres")
	dbPass := ui.NewSignal("")
	sslLabel := ui.NewSignal(sslModeLabels[0])
	adminUser := ui.NewSignal("")
	adminPass := ui.NewSignal("")
	loading := ui.NewSignal(false)
	errMsg := ui.NewSignal("")

	isConnValid := ui.NewMemo(func() bool {
		host := strings.TrimSpace(dbHost.Get())
		name := strings.TrimSpace(dbName.Get())
		port, err := strconv.Atoi(strings.TrimSpace(dbPort.Get()))
		return host != "" && name != "" && err == nil && port >= 1 && port <= 65535
	})

	submit := func() {
		if loading.Get() {
			return
		}
		u := strings.TrimSpace(adminUser.Get())
		p := adminPass.Get()
		if u == "" || p == "" {
			errMsg.Set("请填写管理员用户名和密码")
			return
		}
		if len(p) < 6 {
			errMsg.Set("密码至少6位")
			return
		}

		loading.Set(true)
		errMsg.Set("")

		sslMode := sslModeValues[sslLabel.Get()]
		if sslMode == "" {
			sslMode = "disable"
		}
		req := api.SetupSubmitRequest{
			DatabaseType:     "postgres",
			DatabaseHost:     strings.TrimSpace(dbHost.Get()),
			DatabasePort:     strings.TrimSpace(dbPort.Get()),
			DatabaseName:     strings.TrimSpace(dbName.Get()),
			DatabaseUsername: strings.TrimSpace(dbUser.Get()),
			DatabasePassword: dbPass.Get(),
			DatabaseSSLMode:  sslMode,
			Username:         u,
			Password:         p,
		}

		go func() {
			_, err := app.Client.SubmitSetup(context.Background(), req)
			state.PostUI(uiCtx, func() {
				loading.Set(false)
				if err != nil {
					errMsg.Set(err.Error())
					return
				}
				app.OnSetupComplete(uiCtx)
			})
		}()
	}

	ui.Column().Style(theme.PageCenterStyle).Children(func() {
		ui.Column().Style(
			theme.CardStyle,
			s.Width(s.Fill),
			s.MaxWidth(512),
		).Children(func() {
			// Card Header + Stepper
			ui.Column().Style(
				s.Padding(20, 28),
				s.BorderWidth(0, 0, 1, 0),
				s.BorderColor(theme.ColorBorderLight),
				s.Gap(20),
			).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
					if logo := theme.LogoSVG(); logo != nil {
						ui.Image(logo).Style(s.Width(36), s.Height(36))
					}
					ui.Column().Style(s.Gap(2)).Children(func() {
						ui.Text("初始配置").Style(s.FontSize(16), s.FontWeight(s.Semibold), s.TextColor(theme.ColorTextPrimary))
						ui.Text("完成以下三步即可开始使用").Style(s.FontSize(12), s.TextColor(theme.ColorTextSubtle))
					})
				})

				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
					for idx, label := range setupStepLabels {
						i := idx
						lbl := label
						ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Grow(1)).Children(func() {
							ui.Row().Style(
								s.Width(24),
								s.Height(24),
								s.Radius(12),
								s.Align(s.Center),
								s.Justify(s.Center),
								s.Background(func() s.Color {
									cur := step.Get()
									if i < cur {
										return theme.ColorEmeraldFill
									}
									if i == cur {
										return theme.ColorPrimaryBg
									}
									return theme.ColorSegmentBg
								}),
							).Children(func() {
								ui.Text(func() string {
									if i < step.Get() {
										return "✓"
									}
									return strconv.Itoa(i + 1)
								}).Style(
									s.FontSize(11),
									s.FontWeight(s.Semibold),
									s.TextColor(func() s.Color {
										if i <= step.Get() {
											return theme.ColorWhite
										}
										return theme.ColorTextSubtle
									}),
								)
							})

							ui.Text(lbl).Style(
								s.FontSize(12),
								s.FontWeight(s.Medium),
								s.TextColor(func() s.Color {
									if i <= step.Get() {
										return theme.ColorTextPrimary
									}
									return theme.ColorTextHint
								}),
							)

							if i < len(setupStepLabels)-1 {
								ui.Row().Style(
									s.Height(1),
									s.Grow(1),
									s.Background(func() s.Color {
										if i < step.Get() {
											return theme.ColorEmeraldFill
										}
										return theme.ColorBorder
									}),
								)
							}
						})
					}
				})
			})

			// Card Body
			ui.Column().Style(s.Padding(24, 28), s.Gap(20)).Children(func() {
				// Step 0: Database type
				ui.Show(func() bool { return step.Get() == 0 }, func() {
					ui.Column().Style(s.Gap(16)).Children(func() {
						ui.Column().Style(s.Gap(4)).Children(func() {
							ui.Text("数据库类型").Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(theme.ColorTextPrimary))
							ui.Text("选择用于存储资产与记录的数据库。").Style(s.FontSize(12), s.TextColor(theme.ColorTextSubtle))
						})

						ui.Row().Style(
							s.Width(s.Fill),
							s.Radius(12),
							s.Background(theme.ColorPrimaryBg),
							s.Padding(14, 16),
							s.Align(s.Center),
							s.Justify(s.SpaceBetween),
						).Children(func() {
							ui.Column().Style(s.Gap(2)).Children(func() {
								ui.Text("PostgreSQL").Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(theme.ColorWhite))
								ui.Text("推荐，适合生产环境").Style(s.FontSize(12), s.TextColor(s.RGBA(255, 255, 255, 0.7)))
							})
							ui.Text("✓").Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(theme.ColorWhite))
						})

						ui.Row().Style(
							s.Width(s.Fill),
							s.Justify(s.End),
							s.Padding(16, 0, 0, 0),
							s.BorderWidth(1, 0, 0, 0),
							s.BorderColor(theme.ColorBorderLight),
						).Children(func() {
							ui.PrimaryButton("下一步").Style(theme.BtnPrimaryStyle).OnClick(func() {
								step.Set(1)
							})
						})
					})
				})

				// Step 1: Database connection
				ui.Show(func() bool { return step.Get() == 1 }, func() {
					ui.Column().Style(s.Gap(14)).Children(func() {
						ui.Column().Style(s.Gap(4)).Children(func() {
							ui.Text("数据库连接").Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(theme.ColorTextPrimary))
							ui.Text("填写 PostgreSQL 的连接信息，系统会自动生成连接配置。").Style(s.FontSize(12), s.TextColor(theme.ColorTextSubtle))
						})

						ui.Row().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
							ui.Column().Style(s.Grow(1), s.Gap(6)).Children(func() {
								ui.Text("主机地址").Style(theme.LabelStyle)
								ui.TextInput(dbHost).Placeholder("localhost").Style(theme.InputStyle)
							})
							ui.Column().Style(s.Width(112), s.Gap(6)).Children(func() {
								ui.Text("端口").Style(theme.LabelStyle)
								ui.TextInput(dbPort).Placeholder("5432").Style(theme.InputStyle)
							})
						})

						ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
							ui.Text("数据库名").Style(theme.LabelStyle)
							ui.TextInput(dbName).Placeholder("portfolio").Style(theme.InputStyle)
						})

						ui.Row().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
							ui.Column().Style(s.Grow(1), s.Gap(6)).Children(func() {
								ui.Text("数据库用户").Style(theme.LabelStyle)
								ui.TextInput(dbUser).Placeholder("postgres").Style(theme.InputStyle)
							})
							ui.Column().Style(s.Grow(1), s.Gap(6)).Children(func() {
								ui.Text("数据库密码").Style(theme.LabelStyle)
								ui.TextInput(dbPass).Password(true).Placeholder("未设置可留空").Style(theme.InputStyle)
							})
						})

						ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
							ui.Text("SSL 连接").Style(theme.LabelStyle)
							ui.Select(sslLabel, sslModeLabels).Style(s.Width(s.Fill), s.Height(40))
						})

						ui.Text("本机数据库通常可使用默认值；云数据库请按服务商提供的信息填写。").Style(
							s.FontSize(12),
							s.TextColor(theme.ColorTextSubtle),
						)

						ui.Row().Style(
							s.Width(s.Fill),
							s.Justify(s.SpaceBetween),
							s.Align(s.Center),
							s.Padding(16, 0, 0, 0),
							s.BorderWidth(1, 0, 0, 0),
							s.BorderColor(theme.ColorBorderLight),
						).Children(func() {
							ui.Button("上一步").Style(theme.BtnGhostStyle).OnClick(func() {
								step.Set(0)
							})
							ui.PrimaryButton("下一步").
								Style(theme.BtnPrimaryStyle).
								Disabled(func() bool { return !isConnValid.Get() }).
								OnClick(func() {
									step.Set(2)
								})
						})
					})
				})

				// Step 2: Admin account
				ui.Show(func() bool { return step.Get() == 2 }, func() {
					ui.Column().Style(s.Gap(14)).Children(func() {
						ui.Column().Style(s.Gap(4)).Children(func() {
							ui.Text("创建管理员账户").Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(theme.ColorTextPrimary))
							ui.Text("管理员可以管理用户和系统设置。").Style(s.FontSize(12), s.TextColor(theme.ColorTextSubtle))
						})

						ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
							ui.Text("用户名").Style(theme.LabelStyle)
							ui.TextInput(adminUser).Placeholder("用户名").Style(theme.InputStyle)
						})

						ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
							ui.Text("密码").Style(theme.LabelStyle)
							ui.TextInput(adminPass).Password(true).Placeholder("密码（至少6位）").OnSubmit(submit).Style(theme.InputStyle)
						})

						ui.Show(func() bool { return errMsg.Get() != "" }, func() {
							ui.Row().Style(theme.ErrorBannerStyle).Children(func() {
								ui.Text(errMsg).Style(s.FontSize(12), s.TextColor(theme.ColorRedText))
							})
						})

						ui.Row().Style(
							s.Width(s.Fill),
							s.Justify(s.SpaceBetween),
							s.Align(s.Center),
							s.Padding(16, 0, 0, 0),
							s.BorderWidth(1, 0, 0, 0),
							s.BorderColor(theme.ColorBorderLight),
						).Children(func() {
							ui.Button("上一步").Style(theme.BtnGhostStyle).OnClick(func() {
								errMsg.Set("")
								step.Set(1)
							})
							ui.PrimaryButton(func() string {
								if loading.Get() {
									return "保存中..."
								}
								return "完成配置"
							}).
								Style(theme.BtnPrimaryStyle).
								Disabled(func() bool {
									return loading.Get() || strings.TrimSpace(adminUser.Get()) == "" || adminPass.Get() == ""
								}).
								OnClick(submit)
						})
					})
				})
			})
		})
	})
}
