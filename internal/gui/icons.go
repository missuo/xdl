package gui

import (
	"embed"
	"sync"

	"github.com/egoist/mygo/ui"
)

// The icons come from IconMCP (https://iconmcp.com, MIT licence) and matching
// 16-unit outline paths, stroked in the text's color.
//
//go:embed icons/*.svg
var iconFiles embed.FS

// appIcon is the app's icon for the sidebar, settings, and update sheet.
//
//go:embed appicon.png
var appIcon []byte

var (
	appIconOnce sync.Once
	appIconBM   *ui.Bitmap
)

// appIconBitmap returns the decoded app icon bitmap, once.
func appIconBitmap() *ui.Bitmap {
	appIconOnce.Do(func() {
		appIconBM, _ = ui.DecodeBitmap(appIcon)
	})
	return appIconBM
}

func icon(name string) *ui.SVG {
	data, err := iconFiles.ReadFile("icons/" + name + ".svg")
	if err != nil {
		panic(err)
	}
	return ui.MustParseSVG(data)
}

var (
	iconDownload  = icon("download")
	iconQueue     = icon("queue")
	iconLibrary   = icon("media-library")
	iconSettings  = icon("settings")
	iconLogs      = icon("logs")
	iconFolder    = icon("folder-open")
	iconStop      = icon("stop-circle")
	iconCheck     = icon("circle-check")
	iconBefore    = icon("check")
	iconX         = icon("x-circle")
	iconSkip      = icon("minus-circle")
	iconSchedule  = icon("cron-schedule")
	iconAgent     = icon("ai-agent")
	iconExtension = icon("puzzle-piece")
	iconRefresh   = icon("refresh")
	iconUpdate    = icon("arrow-up-circle")
	iconArrowUp   = icon("arrow-up")
	iconShield    = icon("shield-check")
	iconCopy      = icon("copy")
	iconRepeat    = icon("repeat")
	iconTerminal  = icon("terminal")
	iconSparkles  = icon("sparkles")
)
