package crex

import "fmt"

// Value marked safe to include in a report.
type safe struct {
	value any // The value.
}

// Marks v as fine to include in a report to the developers.
//
// A report must hold none of the user's data, and nothing about the user.
// Message arguments and detail values may hold such data, so a report replaces
// each of them with a marker, unless it is marked safe. Mark a value safe only
// when it can never hold user data, such as a count, an error code, or a
// version of the program. Anywhere but in a report, a value shows the same
// whether it is marked or not. [Builder.Public] is a different mark, for
// another reader: it lets a server show an error's reason to its client.
func Safe(v any) any {
	return safe{value: v}
}

// Writes the value as f's verb and flags would write it unmarked.
func (s safe) Format(f fmt.State, verb rune) {
	fmt.Fprintf(f, fmt.FormatString(f, verb), s.value)
}
