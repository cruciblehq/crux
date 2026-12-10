// Package crex builds errors as they rise through the call stack.
//
// When a function fails, it returns an error that says what it knows about
// the failure. Each function above it that knows more wraps that error with
// what it knows. The error that reaches the top of the stack, such as a
// command or a request handler, then holds everything the functions below
// knew. A function never knows who calls it, so what it adds must be true
// wherever it is called from.
//
// Every function that adds to an error wraps it in a new [Error], so an error
// is a chain of them, which may end with an error from outside code. Each
// [Error] can hold:
//
//   - identities: sentinels that code compares the error against with
//     errors.Is, to tell failures apart;
//   - blame: who is at fault ([Blame]), set only by code that knows, and never
//     changed above it;
//   - description: what failed, such as "cannot pull resource";
//   - reason: why it failed, as one plain clause;
//   - recovery: what the reader can do, as a full sentence;
//   - position: where in a structure the failure was found, such as "stage 2";
//   - details: facts, such as the path or the reference involved;
//   - whether trying again may succeed, and whether a server may show the
//     reason to its client;
//   - where in the code it was made.
//
// [Fail] starts a new error, and [From] wraps the error a call returned. The
// shorthands [Newf], [Userf], [Systemf], and [Developerf] start one, and
// [Wrap], [Wrapf], [At], and [AtName] wrap one. The chain reads as one error:
// [Description] is the outermost description, [Reason] the deepest reason,
// [Recovery] the outermost recovery, and [BlameOf] the blame that an error of
// the chain set.
//
//	return crex.From(err).
//		Description("cannot pull resource").
//		Recovery("Check the reference, then try again.").
//		Err()
//
// Messages keep their format and arguments apart. Arguments are private unless
// marked with [Safe], so that [ReportOf] can describe a failure to the
// developers of a program without data of its user.
//
// [Explain] wraps an error of the operating system, such as ECONNREFUSED or
// ENOSPC, with why the call failed in plain words and whether trying again
// may succeed.
//
// The package also provides a [slog.Handler] that buffers records until it is
// given a [Formatter], since a command line program logs before it has parsed
// its flags. [PrettyFormatter] writes records for people, rendering errors as
// "description: reason. Recovery.", and [JSONFormatter] writes them as JSON.
//
// [Assert] and [Assertf] check conditions only in builds that turn assertions
// on at link time, with -ldflags "-X github.com/cruciblehq/crux/utils/crex.assertions=true".
package crex
