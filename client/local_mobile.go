//go:build !darwin && !linux

package main

import "errors"

// localSupported is false on mobile and Windows: those builds connect to
// a Narthex server running on a macOS or Linux computer instead of
// supervising local apps.
func localSupported() bool { return false }

func (m *Manager) startLocalEngineLocked() error {
	return errors.New("the local service is only available on macOS and Linux")
}
