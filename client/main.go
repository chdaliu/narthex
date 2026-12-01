// Command narthex-client is the Wails v3 desktop and mobile client for a
// Narthex server. It serves the same dashboard UI locally through the
// Wails asset server and proxies its API to the selected server; on
// desktop it can also run the Narthex service in-process.
package main

import (
	"log"
	"net/http"
	"os"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// var (not const) so release builds can inject the tag via -ldflags -X main.version=.
var version = "0.1.0"

func main() {
	if maybeRunHeadless(os.Args[1:]) {
		return
	}

	// The manager is created after the Wails app so mobile builds can use
	// the platform storage path for profiles and sessions. The asset
	// handler is only invoked after Run, by which point mgr is set.
	var mgr *Manager
	app := application.New(application.Options{
		Name:        "Narthex",
		Description: "Manage Narthex services from the desktop or a phone",
		Assets: application.AssetOptions{
			Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if mgr == nil {
					http.Error(w, "starting", http.StatusServiceUnavailable)
					return
				}
				mgr.ServeHTTP(w, r)
			}),
			DisableLogging: true,
		},
		// Server mode (go build -tags server) exposes the same asset handler
		// over HTTP; it is handy for integration tests and headless use.
		Server: application.ServerOptions{
			Host: "127.0.0.1",
			Port: 18080,
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
		IOS: application.IOSOptions{
			EnableBackForwardNavigationGestures: true,
		},
		Android: application.AndroidOptions{
			BackgroundColour: application.NewRGB(11, 13, 18),
		},
		OnShutdown: func() {
			if mgr != nil {
				mgr.Close()
			}
		},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "com.narthex.client",
		},
	})
	m, err := NewManager()
	if err != nil {
		log.Fatal(err)
	}
	mgr = m
	mgr.SetApp(app)

	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "Narthex",
		Width:            1180,
		Height:           780,
		MinWidth:         360,
		MinHeight:        520,
		BackgroundColour: application.NewRGB(11, 13, 18),
		URL:              "/",
	})

	// Start the embedded service (desktop) and select the remembered
	// server before the window loads, so the first paint is the dashboard.
	mgr.Bootstrap()

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
