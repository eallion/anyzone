//go:build !server

package main

import (
	"log"
	"runtime"

	"anyzone/internal/core/assets"
	"anyzone/internal/desktopui"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func main() {
	app, err := NewApp()
	if err != nil {
		log.Fatalf("应用初始化错误: %v", err)
	}
	app.PerfMark("process_start")

	assets.EnsureLinuxDesktopIntegration()
	appIcon := assets.GetAppIconPNG()

	mygo.App.WhenReady(func() {
		model := desktopui.NewModel(app)
		opts := mygo.WindowOptions{
			Title:           "AnyZone",
			Width:           1200,
			Height:          800,
			MinWidth:        960,
			MinHeight:       640,
			StateKey:        "main",
			BackgroundColor: "light-dark(#f7f8fa, #0f172a)",
			Content:         ui.View(model.View),
		}
		if runtime.GOOS == "darwin" {
			opts.TitleBarStyle = mygo.TitleBarHiddenInset
		}
		if err := mygo.App.Dock.SetIcon(appIcon); err != nil {
			log.Printf("设置应用图标失败: %v", err)
		}
		win := mygo.NewWindow(opts)
		model.SetWindow(win)
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatalf("启动 AnyZone 失败: %v", err)
	}
}
