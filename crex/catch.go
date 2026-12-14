package crex

import "runtime/debug"

// Calls f and returns its error, or an error that blames the developers when
// f panics.
//
// A panic is a defect of the program, so the error has [BlameDeveloper], the
// panic value as its reason, and the stack of the panic as the detail "stack".
// Goroutines and handlers call their code through it, so a defect fails one
// piece of work instead of the whole program.
func Catch(f func() error) (err error) {
	defer func() {
		if v := recover(); v != nil {
			err = Fail(nil).
				Reason("the code panicked with %v", v).
				Blame(BlameDeveloper).
				Detail("stack", Safe(string(debug.Stack()))).
				Err()
		}
	}()
	return f()
}
