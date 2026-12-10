// Package retry repeats an operation until it succeeds or time runs out, and
// spaces out repeated attempts with [Backoff].
//
// A [Strategy] decides how long to wait before each attempt. The package
// provides [Constant], [Linear] and [Exponential] waits, and [Jitter] to
// randomize any of them. [Sleep] waits unless a context ends first.
package retry
