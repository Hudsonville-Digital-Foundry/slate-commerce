//go:build !linux && !darwin

package monitor

import "errors"

func diskSpace(string) (used, total int64, err error) { return 0, 0, errors.ErrUnsupported }
