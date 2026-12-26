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
	f, err := sealedFile(p)
	if err != nil {
		return err
	}
	defer f.Close()
	return j.sendFile(f)
}

// Returns a memory file that holds p and can no longer change.
func sealedFile(p []byte) (*os.File, error) {
	fd, err := unix.MemfdCreate("journal", unix.MFD_CLOEXEC|unix.MFD_ALLOW_SEALING)
	if err != nil {
		return nil, crex.From(crex.Explain(err)).
			Reason("a memory file for the journal entry could not be created").
			Err()
	}
	f := os.NewFile(uintptr(fd), "journal")
	if _, err := f.Write(p); err != nil {
		f.Close()
		return nil, crex.From(crex.Explain(err)).
			Reason("the journal entry could not be written to a memory file").
			Err()
	}
	seals := unix.F_SEAL_SHRINK | unix.F_SEAL_GROW | unix.F_SEAL_WRITE | unix.F_SEAL_SEAL
	if _, err := unix.FcntlInt(f.Fd(), unix.F_ADD_SEALS, seals); err != nil {
		f.Close()
		return nil, crex.From(crex.Explain(err)).
			Reason("the memory file of the journal entry could not be sealed").
			Err()
	}
	return f, nil
}

// Sends the descriptor of f over the socket, as a message with no data.
//
// The net package refuses messages with descriptors on a connected datagram
// socket, so the message goes through the socket's descriptor itself.
func (j *journalWriter) sendFile(f *os.File) error {
	raw, err := j.conn.SyscallConn()
	if err != nil {
		return crex.From(crex.Explain(err)).
			Reason("the descriptor of the journald socket could not be obtained").
			Err()
	}
	rights := unix.UnixRights(int(f.Fd()))
	var sendErr error
	err = raw.Write(func(fd uintptr) bool {
		sendErr = unix.Sendmsg(int(fd), nil, rights, nil, 0)
		return !errors.Is(sendErr, unix.EAGAIN)
	})
	if err == nil {
		err = sendErr
	}
	if err != nil {
		return crex.From(crex.Explain(err)).
			Reason("the memory file of the journal entry could not be sent to journald").
			Err()
	}
	return nil
}
