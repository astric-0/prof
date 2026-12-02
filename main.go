package main

import (
	"embed"
	"os"

	"prof/internal/window"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	app, err := NewApp()
	if err != nil {
		window.ShowErrorDialog("Prof — Startup Error", err.Error())
		os.Exit(1)
	}

	err = wails.Run(&options.App{
		Title:     "Prof",
		Width:     460,
		Height:    840,
		MinWidth:  360,
		MinHeight: 540,
		Frameless: true,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 0, G: 0, B: 0, A: 1},
		OnStartup:        app.startup,
		OnShutdown:       app.shutdown,
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId: "prof-astric-0-single-instance",
			OnSecondInstanceLaunch: func(secondInstanceData options.SecondInstanceData) {
				app.ShowAndFocus()
			},
		},
		Bind: []interface{}{
			app,
		},
	})

	if err != nil {
		window.ShowErrorDialog("Prof — Runtime Error", err.Error())
		os.Exit(1)
	}
}
