//go:build !linux

package main

import "net"

// Returns conn, which takes each journal entry in one write. Only Linux has
// journald, so cruxw fails before it would write to it.
func newJournalWriter(conn *net.UnixConn) *net.UnixConn {
	return conn
}
