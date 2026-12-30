package xnet

import (
	"errors"
	"syscall"
)

// Whether err says no connection could be made: nothing listens at the
// address, or no route reaches it.
//
// Such failures often end on their own, as while a machine boots, so a caller
// may try again.
func Unreachable(err error) bool {
	return errors.Is(err, syscall.ECONNREFUSED) ||
		errors.Is(err, syscall.ETIMEDOUT) ||
		errors.Is(err, syscall.EHOSTUNREACH) ||
		errors.Is(err, syscall.ENETUNREACH)
}
