//go:build !darwin && !windows && !linux

package update

func canInstall() error { return ErrUnsupported }

func install(string) (func() error, error) { return nil, ErrUnsupported }

func cleanup() {}

func recordVersion(string) {}
