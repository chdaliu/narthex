//go:build !darwin && !linux

package main

// maybeRunHeadless is desktop-only; mobile/Windows builds always start the
// Wails UI and connect to a remote server.
func maybeRunHeadless([]string) bool { return false }
