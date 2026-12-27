package main

import (
	"log"
	"os"

	"portfolio-management/client/internal/api"
	"portfolio-management/client/internal/state"
	"portfolio-management/client/internal/views"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func main() {
	baseURL := os.Getenv("PORTFOLIO_API_BASE")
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
