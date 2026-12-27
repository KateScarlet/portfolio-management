package main

import (
	"log"
	"os"
	"strings"

	"portfolio-management/client/internal/api"
	"portfolio-management/client/internal/platform"
	"portfolio-management/client/internal/state"
	"portfolio-management/client/internal/views"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func resolveInitialBaseURL() string {
	if envURL := strings.TrimSpace(os.Getenv("PORTFOLIO_API_BASE")); envURL != "" {
		return envURL
	}
	if saved := strings.TrimSpace(platform.GetStorage(state.StorageKeyServerURL)); saved != "" {
		return saved
	}
	if platform.IsDesktop() {
		return state.DefaultDesktopServerURL
	}
	return ""
}

func main() {
	baseURL := resolveInitialBaseURL()
	client := api.NewClient(baseURL)
	appState := state.NewAppState(client)

	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title:   "投资组合管理",
			Width:   1280,
			Height:  820,
			Content: ui.View(func() { views.RootView(appState) }),
		})
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
