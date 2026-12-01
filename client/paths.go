package main

import (
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"

	"narthex/internal/store"
)

// clientDir is where the client keeps its profiles and encrypted sessions.
// Desktop uses the same config directory as the server; mobile uses the
// app's private storage so it does not depend on $HOME (which is often
// unset or read-only in the Android/iOS sandbox).
func clientDir() string {
	if application.System.IsMobile() {
		if p := application.Mobile.StoragePath(); p != "" {
			return filepath.Join(p, "narthex")
		}
		if p, err := os.UserConfigDir(); err == nil && p != "" {
			return filepath.Join(p, "narthex")
		}
		// Last resort: the app cache is writable even when $HOME is not.
		return filepath.Join(os.TempDir(), "narthex")
	}
	return store.Dir()
}
