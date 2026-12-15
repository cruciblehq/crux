//go:build linux

package main

import (
	"errors"
	"net"
	"os"

	"golang.org/x/sys/unix"

	"github.com/cruciblehq/crux/crex"
)

// Description of errors from writing to journald.
const descJournal = "cannot write to journald"

// Writes journal entries to journald, one entry for each call.
//
// An entry goes as one datagram. One too large for a datagram goes in a sealed
// memory file instead, as journald's native protocol allows.
type journalWriter struct {
	conn *net.UnixConn // Socket connected to journald.
}

// Returns a writer of journal entries to conn.
func newJournalWriter(conn *net.UnixConn) *journalWriter {
	return &journalWriter{conn: conn}
}

// Sends the journal entry p.
func (j *journalWriter) Write(p []byte) (int, error) {
	_, err := j.conn.Write(p)
	if errors.Is(err, unix.EMSGSIZE) || errors.Is(err, unix.ENOBUFS) {
		err = j.writeMemfd(p)
	}
	if err != nil {
		return 0, crex.From(crex.Explain(err)).
			Description(descJournal).
			Err()
	}
	return len(p), nil
}

// Sends the journal entry p in a sealed memory file, whose descriptor goes
// over the socket.
func (j *journalWriter) writeMemfd(p []byte) error {
	fd, err := unix.MemfdCreate("journal", unix.MFD_CLOEXEC|unix.MFD_ALLOW_SEALING)
	if err != nil {
		return err
	}
	f := os.NewFile(uintptr(fd), "journal")
	defer f.Close()
	if _, err := f.Write(p); err != nil {
		return err
	}
	seals := unix.F_SEAL_SHRINK | unix.F_SEAL_GROW | unix.F_SEAL_WRITE | unix.F_SEAL_SEAL
	if _, err := unix.FcntlInt(f.Fd(), unix.F_ADD_SEALS, seals); err != nil {
		return err
	}
	_, _, err = j.conn.WriteMsgUnix(nil, unix.UnixRights(int(f.Fd())), nil)
	return err
}
