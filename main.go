package main

import (
	"context"
	"embed"
	"io/fs"
	"log"
	"os"
	"sync"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
)

type App struct {
	ctx           context.Context
	home          string
	live          monitor
	disk          diskScan
	tasks         taskSampler
	operations    sync.Mutex
	plans         map[string]*plan
	exclusions    []string
	settingsError error
}

//go:embed ui
var web embed.FS

func main() {
	home, err := os.UserHomeDir()
	if err != nil {
		log.Fatal(err)
	}
	a := &App{home: home, plans: make(map[string]*plan)}
	a.loadSettings()
	assets, err := fs.Sub(web, "ui")
	if err != nil {
		log.Fatal(err)
	}
	err = wails.Run(&options.App{
		Title: "MacCleaner", Width: 1140, Height: 810, MinWidth: 920, MinHeight: 650,
		HideWindowOnClose: true,
		Mac:               &mac.Options{TitleBar: mac.TitleBarHidden(), WebviewIsTransparent: true, WindowIsTranslucent: true},
		BackgroundColour:  options.NewRGBA(0, 0, 0, 0),
		AssetServer:       &assetserver.Options{Assets: assets},
		OnStartup:         func(ctx context.Context) { a.ctx = ctx; a.startMonitor() },
		Bind:              []interface{}{a},
	})
	if err != nil {
		log.Fatal(err)
	}
}
