//go:build !windows

package thermal

import "errors"

func Load(dllPath string) error { return errors.New("only supported on windows") }
func ParseDJI(raw []byte) ([]float32, int, int, error) {
	return nil, 0, 0, errors.New("only supported on windows")
}
