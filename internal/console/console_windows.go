//go:build windows

package console

import "golang.org/x/sys/windows"

// Enable switches the Windows console to UTF-8 (code page 65001) so that
// non-ASCII paths and messages render correctly in both the CLI and the TUI.
// Errors are ignored: the console may not be attached (e.g. output redirected).
func Enable() {
	_ = windows.SetConsoleCP(65001)
	_ = windows.SetConsoleOutputCP(65001)
}
