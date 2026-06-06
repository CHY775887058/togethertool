package main

import (
	"context"
	"embed"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"

	"togethertool/internal/config"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	// 只加载配置（轻量），其余初始化在 startup 中异步完成
	cfg := config.DefaultConfig()
	if err := cfg.Load(); err != nil {
		cfg = config.DefaultConfig()
	}

	app := NewApp(cfg)

	_ = wails.Run(&options.App{
		Title:  "TogetherTool",
		Width:  1024,
		Height: 768,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 6, G: 8, B: 13, A: 255},
		OnStartup:        app.startup,
		Bind: []interface{}{
			app,
		},
		OnShutdown: func(ctx context.Context) {
			app.shutdown()
		},
	})
}
