//go:build linux || darwin

package monitor

import "syscall"

// diskSpace counts like df does: what only the system may still use isn't
// free.
func diskSpace(path string) (used, total int64, err error) {
	var stat syscall.Statfs_t
	if err := syscall.Statfs(path, &stat); err != nil {
		return 0, 0, err
	}

	block := int64(stat.Bsize)
	used = int64(stat.Blocks-stat.Bfree) * block

	return used, used + int64(stat.Bavail)*block, nil
}
