//go:build !windows

package console

// Enable is a no-op on POSIX systems: terminals use UTF-8 natively.
func Enable() {}
