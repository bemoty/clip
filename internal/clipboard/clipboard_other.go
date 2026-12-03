//go:build !darwin && !linux && !windows

package clipboard

import "errors"

func read() ([]byte, string, error) {
	return nil, "", errors.New("clipboard is not supported on this platform")
}

func write(string) error {
	return errors.New("clipboard is not supported on this platform")
}
