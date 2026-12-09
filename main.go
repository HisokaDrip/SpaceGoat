//go:build windows

package main

import (
	"context"
	"embed"

	"github.com/HisokaDrip/SpaceGoat/internal/core"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	host := &core.Host{}
	app := core.New(host)

	err := wails.Run(&options.App{
		Title:            "SpaceGoat",
		Width:            1320,
		Height:           860,
		MinWidth:         980,
		MinHeight:        640,
		BackgroundColour: &options.RGBA{R: 8, G: 9, B: 14, A: 255},
		AssetServer:      &assetserver.Options{Assets: assets},
		OnStartup: func(ctx context.Context) {
			host.Emit = func(event string, data any) { wruntime.EventsEmit(ctx, event, data) }
			host.PickFolder = func(title string) (string, error) {
				return wruntime.OpenDirectoryDialog(ctx, wruntime.OpenDialogOptions{Title: title})
			}
			host.PickFile = func(title string) (string, error) {
				return wruntime.OpenFileDialog(ctx, wruntime.OpenDialogOptions{Title: title})
			}
			host.Clipboard = func(text string) error { return wruntime.ClipboardSetText(ctx, text) }
			host.Quit = func() { wruntime.Quit(ctx) }
		},
		Bind: []interface{}{app},
		Windows: &windows.Options{
			Theme: windows.Dark,
			CustomTheme: &windows.ThemeSettings{
				DarkModeTitleBar:           windows.RGB(8, 9, 14),
				DarkModeTitleBarInactive:   windows.RGB(14, 15, 22),
				DarkModeTitleText:          windows.RGB(232, 234, 242),
				DarkModeTitleTextInactive:  windows.RGB(139, 144, 165),
				DarkModeBorder:             windows.RGB(40, 36, 70),
				DarkModeBorderInactive:     windows.RGB(24, 25, 34),
				LightModeTitleBar:          windows.RGB(8, 9, 14),
				LightModeTitleBarInactive:  windows.RGB(14, 15, 22),
				LightModeTitleText:         windows.RGB(232, 234, 242),
				LightModeTitleTextInactive: windows.RGB(139, 144, 165),
				LightModeBorder:            windows.RGB(40, 36, 70),
				LightModeBorderInactive:    windows.RGB(24, 25, 34),
			},
			WebviewUserDataPath: "",
		},
	})
	if err != nil {
		println("Error:", err.Error())
	}
}
