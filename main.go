package main

import (
	"embed"
	"log"

	"torrento/app"

	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed all:frontend/dist
var assets embed.FS

func init() {
	// Register the queue:update event with its typed payload.
	application.RegisterEvent[app.QueueUpdate]("queue:update")
	// Register the queue:removed event with its typed payload.
	application.RegisterEvent[app.QueueRemoved]("queue:removed")
}

func main() {
	// Create the queue service.
	qa := app.NewQueueService()

	// Create a new Wails application.
	wapp := application.New(application.Options{
		Name:        "torrento",
		Description: "A torrent download manager",
		Services: []application.Service{
			application.NewService(qa),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	// Inject Wails managers into the queue service.
	qa.SetWailsManagers(wapp.Event, wapp.Dialog)

	// Create the main window.
	wapp.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:  "torrento",
		Width:  1000,
		Height: 700,
		Mac: application.MacWindow{
			InvisibleTitleBarHeight: 50,
			Backdrop:                application.MacBackdropTranslucent,
			TitleBar:                application.MacTitleBarHiddenInset,
		},
		BackgroundColour: application.NewRGB(250, 250, 250),
		URL:              "/",
	})

	// Run the application.
	if err := wapp.Run(); err != nil {
		log.Fatal(err)
	}
}
