//go:build !windows

package tray

import "errors"

// Run is the Windows tray; elsewhere there's none.
func Run(string) error {
	return errors.New("the tray is Windows-only: run addon sync --every 30m instead")
}
