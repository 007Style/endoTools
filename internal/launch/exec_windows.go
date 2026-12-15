//go:build windows

package launch

import (
	"context"
	"os"
)

// Exec runs the tool as a child with inherited stdio and exits with its code,
// because Windows has no exec that replaces a process.
func Exec(path string, argv []string) error {
	code, err := Child(context.Background(), path, argv, os.Stdin, os.Stdout, os.Stderr)
	if err != nil {
		return err
	}
	os.Exit(code)
	return nil
}
