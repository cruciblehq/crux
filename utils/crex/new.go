package crex

import "errors"

// Declares an identity: a sentinel that code compares errors against with
// errors.Is.
//
// Declare identities as package variables in errors.go. When no error of a
// chain has a description, the text of an identity says what failed
// ([Description]).
func New(text string) error {
	return errors.New(text)
}

// Returns a new error with identity and the formatted reason, without a
// blame.
//
// Use it when the code cannot know who is at fault, such as for a value that
// breaks a rule, which may come from a user or from a program.
func Newf(identity error, format string, args ...any) error {
	return Fail(identity).
		Reason(format, args...).
		build()
}

// Returns a new error with identity and the formatted reason, blaming whoever
// made the request.
func Userf(identity error, format string, args ...any) error {
	return Fail(identity).
		Reason(format, args...).
		Blame(BlameUser).
		build()
}

// Returns a new error with identity and the formatted reason, blaming the
// environment, such as the machine or the network.
func Systemf(identity error, format string, args ...any) error {
	return Fail(identity).
		Reason(format, args...).
		Blame(BlameSystem).
		build()
}

// Returns a new error with identity and the formatted reason, blaming the
// developers of the program, such as for a required argument that is
// missing.
func Developerf(identity error, format string, args ...any) error {
	return Fail(identity).
		Reason(format, args...).
		Blame(BlameDeveloper).
		build()
}
