package crex

import "errors"

// Returns the crex errors of err's chain, outermost first, and the error from
// outside code that ends the chain, if any.
//
// An error from outside code that wraps crex errors, such as one made by
// errors.Join, is looked through to the errors it wraps.
func chain(err error) ([]*Error, error) {
	var e *Error
	if !errors.As(err, &e) {
		return nil, err
	}
	var errs []*Error
	for {
		errs = append(errs, e)
		if e.cause == nil {
			return errs, nil
		}
		if !errors.As(e.cause, &e) {
			return errs, errs[len(errs)-1].cause
		}
	}
}

// Returns what failed, as said by the outermost error of the chain that says it.
//
// An error says what failed with its description, or else with its identity.
// Returns the empty string when none says.
func Description(err error) string {
	errs, _ := chain(err)
	for _, e := range errs {
		if !e.description.empty() {
			return e.description.String()
		}
		if len(e.identities) > 0 {
			return e.identities[0].Error()
		}
	}
	return ""
}

// Returns why the failure happened, followed by where in a structure it was
// found, as in `name "x" is not a label (at stage 2 > step 1)`.
//
// The reason is the one of the deepest error of the chain that gives one,
// since it is the most specific. When none gives one, the text of the error
// from outside code that ends the chain stands in for it.
func Reason(err error) string {
	if err == nil {
		return ""
	}
	errs, root := chain(err)
	reason := deepestReason(errs)
	if reason == "" && root != nil {
		reason = root.Error()
	}
	return appendBreadcrumb(reason, positions(errs))
}

// Returns the reason of the deepest of errs that gives one, or the empty string.
func deepestReason(errs []*Error) string {
	for i := len(errs) - 1; i >= 0; i-- {
		if !errs[i].reason.empty() {
			return errs[i].reason.String()
		}
	}
	return ""
}

// Returns where in a structure the failure was found, as all of errs give it,
// outermost first.
func positions(errs []*Error) []segment {
	var path []segment
	for _, e := range errs {
		path = append(path, e.position...)
	}
	return path
}

// Returns what the reader can do, as said by the outermost error of the chain
// that says it, or the empty string.
//
// The outermost recovery is the most specific, since the function that added
// it knew the most about the reader.
func Recovery(err error) string {
	errs, _ := chain(err)
	for _, e := range errs {
		if !e.recovery.empty() {
			return e.recovery.String()
		}
	}
	return ""
}

// Returns who is at fault, as set by an error of the chain, or [BlameUnknown]
// when none set it.
func BlameOf(err error) Blame {
	errs, _ := chain(err)
	for i := len(errs) - 1; i >= 0; i-- {
		if errs[i].blame != BlameUnknown {
			return errs[i].blame
		}
	}
	return BlameUnknown
}

// Whether trying again may succeed, as said by an error of the chain.
func IsTransient(err error) bool {
	errs, _ := chain(err)
	for _, e := range errs {
		if e.transient {
			return true
		}
	}
	return false
}

// Returns the value of the detail with key, as set by the outermost error of
// the chain that has it, and whether one has it.
//
// A value marked [Safe] is returned without its mark.
func DetailOf(err error, key string) (any, bool) {
	errs, _ := chain(err)
	for _, e := range errs {
		for _, d := range e.details {
			if d.key != key {
				continue
			}
			if v, ok := d.value.(safe); ok {
				return v.value, true
			}
			return d.value, true
		}
	}
	return nil, false
}

// Returns the reason a server may show to its client, and whether there is
// one.
//
// It is the deepest reason at or below the outermost error marked public
// ([Builder.Public]), followed by where in a structure the failure was found.
func PublicReason(err error) (string, bool) {
	errs, _ := chain(err)
	for i, e := range errs {
		if !e.public {
			continue
		}
		if reason := deepestReason(errs[i:]); reason != "" {
			return appendBreadcrumb(reason, positions(errs[i:])), true
		}
		return "", false
	}
	return "", false
}
