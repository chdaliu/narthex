//go:build !darwin && !linux

package main

import "errors"

// localSupported is false on mobile and Windows: those builds connect to
// a Narthex server running on a desktop instead of supervising local apps.
func localSupported() bool { return false }

func (m *Manager) startLocalEngineLocked() error {
	return errors.New("the local service is only available on macOS and Linux")
}

func (m *Manager) setupLocalLocked(LocalSetup) (LocalSetupResult, error) {
	return LocalSetupResult{}, errors.New("the local service is only available on macOS and Linux")
}

func (m *Manager) restartLocalLocked() error {
	return errors.New("the local service is only available on macOS and Linux")
}

func (m *Manager) localAutostartStatusLocked() (bool, bool, bool, string) {
	return false, false, false, ""
}

func (m *Manager) localBrewManagedLocked() bool { return false }

func (m *Manager) setLocalAutostartLocked(bool) error {
	return errors.New("the local service is only available on macOS and Linux")
}
