package crex

import (
	"fmt"
	"runtime"
	"strconv"
)

// Whether failed assertions panic, as text. A debug build sets it at link time
// with -ldflags "-X github.com/cruciblehq/crux/utils/crex.assertions=true".
var assertions = "false"

// Whether failed assertions panic. Text that does not parse is false.
var assertionsOn, _ = strconv.ParseBool(assertions)

// Panics with message when condition is false, in builds that turn assertions
// on, and does nothing otherwise.
//
// Assertions are off unless a build sets assertions at link time, so that a
// release build never panics.
func Assert(condition bool, message string) {
	if !condition && assertionsOn {
		failAssertion(message)
	}
}

// Panics with the formatted message when condition is false, in builds that
// turn assertions on ([Assert]), and does nothing otherwise.
func Assertf(condition bool, format string, args ...any) {
	if !condition && assertionsOn {
		failAssertion(fmt.Sprintf(format, args...))
	}
}

// Panics with message and the location of the failed assertion.
func failAssertion(message string) {
	_, file, line, _ := runtime.Caller(2)
	panic(fmt.Sprintf("assertion failed: %s\n  at %s:%d", message, file, line))
}
