package crex

import (
	"fmt"
	"io"
	"log/slog"
	"path"
)

// Key that marks a logged value as a crex error, for the formatters.
const crexErrorMarker = "!github.com/cruciblehq/crux/utils/crex.Error"

// Attribute keys of a logged crex error, shared by the error and the
// formatters.
const (
	attrBlame       = "blame"       // Who is at fault.
	attrDescription = "description" // What failed.
	attrReason      = "reason"      // Why it failed.
	attrRecovery    = "recovery"    // What the reader can do.
	attrCause       = "cause"       // Error from outside code that ends the chain, when crex gave the reason.
	attrTransient   = "transient"   // Whether trying again may succeed.
	attrDetails     = "details"     // Facts about the failure.
	attrOrigin      = "origin"      // Where in the code the chain started.
)

// Text of a failure that nothing describes.
const unnamedFailure = "failure"

// Error that wraps another error with what one function knows about a
// failure.
//
// A function that fails returns an Error. Each function above it that knows
// more about the failure wraps the error it got in a new Error, with what it
// knows. The wrapped error is kept as the cause, so nothing a function added
// is lost, and the errors form a chain. Make them with [Fail] and [From], or
// with the shorthands such as [Newf] and [Wrap]. Read the chain as one error
// with [Description], [Reason], [Recovery], [BlameOf], and the other
// accessors.
type Error struct {
	identities  []error   // Sentinels the error matches with errors.Is.
	blame       Blame     // Who is at fault, as far as the function that made the error knew.
	description message   // What failed, in the terms of the function that made the error.
	reason      message   // Why the failure happened.
	recovery    message   // What the reader can do.
	position    []segment // Where in a structure the failure was found, outermost first.
	details     []detail  // Facts about the failure.
	transient   bool      // Whether trying again may succeed.
	public      bool      // Whether a server may show the reason to its client.
	secondary   []error   // Failures that happened while handling this one.
	pcs         []uintptr // Where in the code the error was made: the whole stack when it starts the chain, one call otherwise.
	cause       error     // Error it wraps, or nil.
}

// Renders the error as "description: reason", with the position of the
// failure after the reason ([Description], [Reason]).
func (e *Error) Error() string {
	description, reason := Description(e), Reason(e)
	switch {
	case description == "" && reason == "":
		return unnamedFailure
	case description == "":
		return reason
	case reason == "":
		return description
	}
	return fmt.Sprintf("%s: %s", description, reason)
}

// Exposes the identities and the cause of the error for errors.Is and
// errors.As.
//
// Secondary errors are left out, since they did not cause the failure.
func (e *Error) Unwrap() []error {
	out := make([]error, 0, len(e.identities)+1)
	out = append(out, e.identities...)
	if e.cause != nil {
		out = append(out, e.cause)
	}
	return out
}

// Implements fmt.Formatter.
//
// The verbs v and s write [Error.Error], and q writes it quoted. The verb v
// with the flag + writes each error of the chain on its own line, with where
// in the code it was made, followed by the error from outside code that ends
// the chain, if any.
func (e *Error) Format(f fmt.State, verb rune) {
	switch {
	case verb == 'v' && f.Flag('+'):
		writeChain(f, e)
	case verb == 'q':
		fmt.Fprintf(f, "%q", e.Error())
	default:
		_, _ = io.WriteString(f, e.Error())
	}
}

// Implements [slog.LogValuer].
//
// Holds what the chain says as a whole: the blame when it is known, the
// description, the reason, the recovery, whether trying again may succeed,
// the details of all its errors, and where the chain started. The error from
// outside code that ends the chain is included as the cause when crex gave
// the reason, since otherwise its text is the reason.
func (e *Error) LogValue() slog.Value {
	errs, root := chain(e)
	attrs := []slog.Attr{
		slog.Bool(crexErrorMarker, true),
		slog.String(attrDescription, Description(e)),
	}
	if blame := BlameOf(e); blame != BlameUnknown {
		attrs = append(attrs, slog.String(attrBlame, blame.String()))
	}
	if reason := Reason(e); reason != "" {
		attrs = append(attrs, slog.String(attrReason, reason))
	}
	if recovery := Recovery(e); recovery != "" {
		attrs = append(attrs, slog.String(attrRecovery, recovery))
	}
	if root != nil && deepestReason(errs) != "" {
		attrs = append(attrs, slog.String(attrCause, root.Error()))
	}
	if IsTransient(e) {
		attrs = append(attrs, slog.Bool(attrTransient, true))
	}
	if details := detailAttrs(errs); len(details) > 0 {
		attrs = append(attrs, slog.Group(attrDetails, details...))
	}
	if o := originOf(errs[len(errs)-1].pcs); o.Function != "" {
		attrs = append(attrs, slog.String(attrOrigin, fmt.Sprintf("%s (%s:%d)", o.Function, path.Base(o.File), o.Line)))
	}
	return slog.GroupValue(attrs...)
}

// Returns the details of all of errs as attribute key and value pairs,
// outermost error first.
func detailAttrs(errs []*Error) []any {
	var out []any
	for _, e := range errs {
		for _, d := range e.details {
			out = append(out, d.key, d.text())
		}
	}
	return out
}

// Writes each error of the chain of e on its own line, outermost first, then
// the error from outside code that ends the chain, if any.
func writeChain(w io.Writer, e *Error) {
	errs, root := chain(e)
	for i, c := range errs {
		if i > 0 {
			_, _ = io.WriteString(w, "\n")
		}
		_, _ = io.WriteString(w, c.summary())
		if o := originOf(c.pcs); o.Function != "" {
			fmt.Fprintf(w, " (%s %s:%d)", o.Function, o.File, o.Line)
		}
	}
	if root != nil {
		fmt.Fprintf(w, "\ncause: %s", root.Error())
	}
}

// Returns what the error alone says, without the errors it wraps, as in
// `invalid version: version "1.x" is not valid`.
func (e *Error) summary() string {
	name := e.description.String()
	if name == "" && len(e.identities) > 0 {
		name = e.identities[0].Error()
	}
	text := withPath(name, e.position)
	if !e.reason.empty() {
		text = fmt.Sprintf("%s: %s", text, e.reason.String())
	}
	return text
}
