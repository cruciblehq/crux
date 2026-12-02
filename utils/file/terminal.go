package file

import "os"

// Whether f is an interactive terminal.
//
// A file that cannot be inspected is not a terminal.
func IsTerminal(f *os.File) bool {
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}
