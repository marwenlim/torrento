package main

import (
	"embed"
	"log"
	"os"
	"os/signal"
	"syscall"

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

	// Restore the persisted queue before the window opens (FR-004). A missing or
	// corrupted file yields an empty queue, never a crash (FR-011).
	if err := qa.Load(); err != nil {
		log.Printf("torrento: could not load saved queue: %v", err)
	}

	// Persist the queue and stop all active downloads on a terminal signal
	// (Ctrl+C / SIGTERM) before the process exits (FR-003, FR-011). Per-change
	// saves already keep the file current for ungraceful exits; this covers
	// graceful signal-driven exits.
	go func() {
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
		<-sig
		if err := qa.Save(); err != nil {
			log.Printf("torrento: could not save queue on shutdown: %v", err)
		}
		qa.Close() // stop active downloads and free their slots
		os.Exit(0)
	}()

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
	// Persist on graceful termination (window close / normal exit) and stop all
	// active downloads.
	qa.Close()
	if err := qa.Save(); err != nil {
		log.Printf("torrento: could not save queue on exit: %v", err)
	}
}
