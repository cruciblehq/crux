package crex

import (
	"errors"
	"slices"
	"strconv"
)

// Key of the detail that holds a blame the error was given but could not keep.
const ignoredBlameKey = "ignored_blame"

// Builds an [Error], one fact at a time.
//
// Start with [Fail] for a new error, or with [From] to wrap the error a call
// returned. Each Builder method adds one fact, and [Builder.Err] returns the
// error. A function never knows who calls it, so it should only add facts that
// are true wherever the function is called from. A builder is used once.
type Builder struct {
	result Error // Error being built.
	none   bool  // Whether there is no error, so that Err returns nil.
}

// Starts wrapping err, the error a call returned.
//
// err may come from crex or from outside code. When err is nil, [Builder.Err]
// returns nil, so the result of a call can be passed without checking it.
func From(err error) *Builder {
	return &Builder{
		result: Error{
			cause: err,
		},
		none: err == nil,
	}
}

// Starts a new error.
//
// Use it when the code finds a failure itself, such as a value that breaks a
// rule, rather than getting an error from a call. identity is a sentinel that
// code can compare the error against with errors.Is. It may be nil when no
// code needs to tell the failure apart, and then give the error a description
// ([Builder.Description]).
func Fail(identity error) *Builder {
	b := &Builder{}
	if identity != nil {
		b.result.identities = []error{identity}
	}
	return b
}

// Adds sentinels that the error matches with errors.Is.
func (b *Builder) Is(identities ...error) *Builder {
	b.result.identities = append(b.result.identities, identities...)
	return b
}

// Sets what failed, such as "cannot pull resource".
//
// The reader sees the outermost description of the chain ([Description]).
func (b *Builder) Description(format string, args ...any) *Builder {
	b.result.description = message{
		format: format,
		args:   args,
	}
	return b
}

// Sets why the failure happened.
//
// The reader sees the deepest reason of the chain ([Reason]).
func (b *Builder) Reason(format string, args ...any) *Builder {
	b.result.reason = message{
		format: format,
		args:   args,
	}
	return b
}

// Sets what the reader can do about the failure, as a full sentence, such as
// "Fix crucible.yaml, then try again."
//
// Set it only when it holds for any reader the error could reach. The reader
// sees the outermost recovery of the chain ([Recovery]).
func (b *Builder) Recovery(format string, args ...any) *Builder {
	b.result.recovery = message{
		format: format,
		args:   args,
	}
	return b
}

// Sets who is at fault for the failure.
//
// Set it only when the code knows. A blame that an error below already has
// is never changed ([Builder.Err]).
func (b *Builder) Blame(blame Blame) *Builder {
	b.result.blame = blame
	return b
}

// Marks the failure as one that trying again may fix.
func (b *Builder) Transient() *Builder {
	b.result.transient = true
	return b
}

// Lets a server show the reason of the error to its client.
//
// A server answers a failed request with a plain message by default, since the
// reason of a failure can reveal what the client must not see, such as the
// files or the state of the server. Mark an error public when its reason is
// about the request itself, such as a value of the request that breaks a
// rule. The mark also covers the errors it wraps, so a server can mark the
// error of a check it called ([PublicReason]). [Safe] is a different mark,
// for another reader: it lets a report to the developers include a value.
func (b *Builder) Public() *Builder {
	b.result.public = true
	return b
}

// Adds a fact about the failure, such as the path or the reference involved.
func (b *Builder) Detail(key string, value any) *Builder {
	b.result.details = append(b.result.details, detail{
		key:   key,
		value: value,
	})
	return b
}

// Adds where in an ordered structure the failure was found, by the 1-based
// ordinal of an entry, as in "stage 2".
func (b *Builder) At(label string, ordinal int) *Builder {
	b.result.position = append(b.result.position, segment{
		label: label,
		value: strconv.Itoa(ordinal),
	})
	return b
}

// Adds where in a structure the failure was found, by the name of an entry,
// as in `stage "build"`.
func (b *Builder) AtName(label, name string) *Builder {
	b.result.position = append(b.result.position, segment{
		label: label,
		value: name,
		named: true,
	})
	return b
}

// Adds a failure that happened while handling this one, such as a cleanup
// that failed.
//
// It is kept for logs and reports, but it did not cause the failure, so
// errors.Is does not match it. A nil err adds nothing.
func (b *Builder) Secondary(err error) *Builder {
	if err != nil {
		b.result.secondary = append(b.result.secondary, err)
	}
	return b
}

// Returns the error, or nil when the builder started from a nil error.
//
// When an error below already has a blame, a different blame given here is
// dropped, since one of the two functions assumed too much. Builds with
// assertions on fail an assertion ([Assert]). Other builds keep the blame
// below and add the dropped one as a detail.
func (b *Builder) Err() error {
	return b.build()
}

// Returns the error being built.
//
// Every crex function that returns an error calls it directly, so that the
// code that made the error is always the same number of calls up the stack
// ([stackSkip]). An error that starts a chain keeps the whole stack, and any
// other keeps only the call that made it.
func (b *Builder) build() error {
	if b.none {
		return nil
	}
	e := b.result
	var below *Error
	startsChain := !errors.As(e.cause, &below)
	if startsChain {
		e.pcs = callers(stackDepth)
	} else {
		e.pcs = callers(1)
	}
	if e.blame != BlameUnknown {
		if kept := BlameOf(e.cause); kept != BlameUnknown && kept != e.blame {
			Assertf(false, "blame %s given to an error whose blame is %s", e.blame, kept)
			e.details = append(slices.Clip(e.details), detail{
				key:   ignoredBlameKey,
				value: Safe(e.blame.String()),
			})
			e.blame = BlameUnknown
		}
	}
	return &e
}
