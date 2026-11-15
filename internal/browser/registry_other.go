//go:build !windows

package browser

import "errors"

type systemRegistry struct{}

func (systemRegistry) ReadDefault(string) (string, error) {
	return "", errors.New("Windows registration unavailable")
}
func (systemRegistry) WriteDefault(string, string) error {
	return errors.New("Windows registration unavailable")
}
func (systemRegistry) DeleteDefault(string) error {
	return errors.New("Windows registration unavailable")
}
