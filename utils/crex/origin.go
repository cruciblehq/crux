package crex

import (
	"path"
	"runtime"
	"strings"
)

// Number of calls kept from the stack where a chain of errors starts.
const stackDepth = 32

// Calls on the stack above the code that makes an error: runtime.Callers,
// callers, Builder.build, and the crex function the code called.
const stackSkip = 4

// Location in source code.
type Frame struct {
	Function string `codec:"function"` // Qualified name of the function.
	File     string `codec:"file"`     // Source file, named by its package path and base name.
	Line     int    `codec:"line"`     // Line in the source file.
}

// Returns up to n program counters of the calls on the stack, starting with
// the code that called the crex function that makes an error.
//
// Must be called by [Builder.build] only, which every crex function that
// returns an error calls directly ([stackSkip]).
func callers(n int) []uintptr {
	pcs := make([]uintptr, n)
	return pcs[:runtime.Callers(stackSkip, pcs)]
}

// Returns the frames of the calls of pcs, innermost first.
func framesOf(pcs []uintptr) []Frame {
	if len(pcs) == 0 {
		return nil
	}
	var out []Frame
	frames := runtime.CallersFrames(pcs)
	for {
		f, more := frames.Next()
		if f.Function != "" {
			out = append(out, Frame{
				Function: f.Function,
				File:     sourceFile(f.Function, f.File),
				Line:     f.Line,
			})
		}
		if !more {
			return out
		}
	}
}

// Returns the frame of the first call of pcs, or the zero frame when there
// is none.
func originOf(pcs []uintptr) Frame {
	frames := framesOf(pcs)
	if len(frames) == 0 {
		return Frame{}
	}
	return frames[0]
}

// Returns the file of function, named by the package path of the function and
// the base name of file.
//
// The directory where the program was built is left out, since it can name
// the user who built it.
func sourceFile(function, file string) string {
	return path.Join(packagePath(function), path.Base(file))
}

// Returns the package path of a qualified function name, such as
// "example.com/a/b" for "example.com/a/b.(*T).Method".
func packagePath(function string) string {
	slash := strings.LastIndex(function, "/")
	dot := strings.Index(function[slash+1:], ".")
	if dot < 0 {
		return function
	}
	return function[:slash+1+dot]
}
