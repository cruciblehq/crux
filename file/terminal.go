package file

import (
	"os"

	"golang.org/x/term"
)

// Whether f is an interactive terminal.
//
// The terminal driver decides, since other character devices, such as
// /dev/null, are not terminals.
func IsTerminal(f *os.File) bool {
	return term.IsTerminal(int(f.Fd()))
}
