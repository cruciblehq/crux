package crex

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"syscall"
)

// Number of hexadecimal digits of a report fingerprint.
const fingerprintLength = 16

// What the developers of a program need to know about a failure, without data
// of its user.
//
// Arguments of messages, values of details, and names in positions are
// replaced by a marker unless they are marked [Safe]. Source files are
// named by package rather than by the directory where the program was
// built. The program adds what only it knows, such as its version, to
// Context.
type Report struct {
	Fingerprint string            `codec:"fingerprint"` // Same for reports of the same failure, to group them.
	Blame       Blame             `codec:"blame"`       // Who is at fault, empty when nobody knew.
	Transient   bool              `codec:"transient"`   // Whether trying again may succeed.
	Errors      []ReportedError   `codec:"errors"`      // Crex errors of the chain, outermost first.
	Cause       string            `codec:"cause"`       // Type of the error from outside code that ends the chain, if any.
	Stack       []Frame           `codec:"stack"`       // Calls on the stack where the chain started, innermost first.
	Secondary   []Report          `codec:"secondary"`   // Failures that happened while handling this one.
	Context     map[string]string `codec:"context"`     // Facts the program adds, such as its version.
}

// One error of a [Report]: what one function added about the failure.
type ReportedError struct {
	Identities  []string          `codec:"identities"`  // Texts of the sentinels of the error.
	Blame       Blame             `codec:"blame"`       // Who the error blames, empty when it does not say.
	Description string            `codec:"description"` // What failed, with private values left out.
	Reason      string            `codec:"reason"`      // Why it failed, with private values left out.
	Recovery    string            `codec:"recovery"`    // What the reader can do, with private values left out.
	Position    string            `codec:"position"`    // Where in a structure, with names left out.
	Details     map[string]string `codec:"details"`     // Facts, with private values left out.
	Origin      Frame             `codec:"origin"`      // Where in the code the error was made.
}

// Returns the report of err.
//
// A nil err returns an empty report.
func ReportOf(err error) Report {
	if err == nil {
		return Report{}
	}
	errs, root := chain(err)
	r := Report{
		Blame:     BlameOf(err),
		Transient: IsTransient(err),
		Cause:     causeType(root),
		Context:   map[string]string{},
	}
	for _, e := range errs {
		r.Errors = append(r.Errors, reportedError(e))
		for _, sec := range e.secondary {
			r.Secondary = append(r.Secondary, ReportOf(sec))
		}
	}
	if len(errs) > 0 {
		r.Stack = framesOf(errs[len(errs)-1].pcs)
	}
	r.Fingerprint = fingerprint(r)
	return r
}

// Returns what e holds, with private values left out.
func reportedError(e *Error) ReportedError {
	out := ReportedError{
		Blame:       e.blame,
		Description: e.description.redacted(),
		Reason:      e.reason.redacted(),
		Recovery:    e.recovery.redacted(),
		Position:    pathText(e.position, true),
		Origin:      originOf(e.pcs),
	}
	for _, id := range e.identities {
		out.Identities = append(out.Identities, id.Error())
	}
	if len(e.details) > 0 {
		out.Details = make(map[string]string, len(e.details))
		for _, d := range e.details {
			out.Details[d.key] = d.redacted()
		}
	}
	return out
}

// Returns the type of root, followed by the text of the system error code it
// holds, if any, since neither can hold data of the user.
func causeType(root error) string {
	if root == nil {
		return ""
	}
	text := fmt.Sprintf("%T", root)
	var errno syscall.Errno
	if errors.As(root, &errno) {
		text = fmt.Sprintf("%s (%s)", text, errno.Error())
	}
	return text
}

// Returns a fingerprint that is the same for reports of the same failure.
//
// It covers the identities of the errors, where in the code the chain started,
// and the type of the error that ends it, but not the values involved, so the
// same failure with other values has the same fingerprint.
func fingerprint(r Report) string {
	h := sha256.New()
	for _, e := range r.Errors {
		for _, id := range e.Identities {
			_, _ = io.WriteString(h, id)
			_, _ = h.Write([]byte{0})
		}
	}
	if n := len(r.Errors); n > 0 {
		o := r.Errors[n-1].Origin
		fmt.Fprintf(h, "%s\x00%s\x00", o.Function, o.File)
	}
	_, _ = io.WriteString(h, r.Cause)
	return hex.EncodeToString(h.Sum(nil))[:fingerprintLength]
}
