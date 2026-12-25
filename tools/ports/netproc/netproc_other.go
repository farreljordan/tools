//go:build !linux && !darwin && !windows

package netproc

import "errors"

const (
	Graceful  = true
	systemPID = 1
)

func Reserved(int) bool         { return false }
func list() ([]Listener, error) { return nil, errors.New("not available on this system") }
func alive(Proc) bool           { return false }
func end(Proc, bool) error      { return ErrDenied }
