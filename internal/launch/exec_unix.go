//go:build !windows

package launch

import (
	"os"
	"syscall"
)

// Exec replaces the endy process with the tool. On success it never returns,
// so the tool's exit code becomes endy's own.
func Exec(path string, argv []string) error {
	return syscall.Exec(path, argv, os.Environ())
}
