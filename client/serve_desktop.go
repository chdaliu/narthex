//go:build darwin || linux

package main

import (
	"errors"
	"flag"
	"log"
	"path/filepath"

	"narthex/internal/engine"
	"narthex/internal/restart"
	"narthex/internal/store"
)

// maybeRunHeadless runs the Narthex service without the Wails GUI. The
// autostart task installed by the client executes `<client> serve
// --config <server config>`, so this branch is what runs at login.
func maybeRunHeadless(args []string) bool {
	if len(args) == 0 {
		return false
	}
	switch args[0] {
	case "serve", "start", "--serve":
	default:
		return false
	}
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	configPath := fs.String("config", filepath.Join(store.Dir(), store.ConfigFile), "config file path")
	port := fs.Int("port", 0, "override listen port")
	hostname := fs.String("hostname", "", "override listen hostname")
	lang := fs.String("lang", "", "language: en | zh-CN | zh-TW")
	fs.Parse(args[1:])

	e, err := engine.Start(engine.Options{
		ConfigPath: *configPath,
		Port:       *port,
		Hostname:   *hostname,
		Lang:       *lang,
		Restart: func() {
			if err := restart.Self(); err != nil {
				log.Printf("restart: %v", err)
			}
		},
	})
	if err != nil {
		if errors.Is(err, engine.ErrAlreadyRunning) {
			log.Printf("narthex service is already running")
			return true
		}
		log.Fatal(err)
	}
	log.Printf("narthex service listening on %s", e.URL)
	if err := e.Serve(); err != nil {
		log.Fatal(err)
	}
	return true
}
