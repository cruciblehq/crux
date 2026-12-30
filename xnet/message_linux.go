//go:build linux

package xnet

import (
	"errors"
	"io"
	"net"
	"os"
	"runtime"

	"golang.org/x/sys/unix"

	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/xos"
)

// Descriptions of errors from sending and receiving messages.
const (
	descSend    = "failed to send a message over a Unix socket"
	descReceive = "failed to receive a message over a Unix socket"
)

// Size of one descriptor in a message's control data.
const descriptorSize = 4

// Sends msg as one message over conn, with copies of the files' descriptors
// attached.
//
// The message goes through the socket's descriptor itself, since the net
// package refuses descriptors on a connected datagram socket. msg may be
// empty when files are attached.
func SendFiles(conn *net.UnixConn, msg []byte, files ...*os.File) error {
	raw, err := conn.SyscallConn()
	if err != nil {
		return crex.From(err).
			Description(descSend).
			Err()
	}
	var rights []byte
	if len(files) > 0 {
		fds := make([]int, 0, len(files))
		for _, f := range files {
			fds = append(fds, int(f.Fd()))
		}
		rights = unix.UnixRights(fds...)
	}
	var sendErr error
	err = raw.Write(func(fd uintptr) bool {
		sendErr = sendRetrying(int(fd), msg, rights)
		return !errors.Is(sendErr, unix.EAGAIN)
	})
	runtime.KeepAlive(files)
	if err = errors.Join(err, sendErr); err != nil {
		return crex.From(crex.Explain(err)).
			Description(descSend).
			Err()
	}
	return nil
}

// Sends msg with the control data rights on the socket fd, trying again when
// a signal interrupts the call.
func sendRetrying(fd int, msg, rights []byte) error {
	for {
		err := unix.Sendmsg(fd, msg, rights, nil, 0)
		if !errors.Is(err, unix.EINTR) {
			return err
		}
	}
}

// Receives the next message on conn, whole, with up to maxFiles descriptors
// attached to it.
//
// Waits for a message to arrive, and learns its size before reading it, so no
// message is cut short. The descriptors arrive closed on exec, so no program
// the process starts inherits them. A message with no bytes and no descriptors
// is the end of the connection, and returns io.EOF, so senders never send one.
// Messages are received from one goroutine at a time. Fails with
// [ErrInvalidMessage] when the message carries more than maxFiles descriptors,
// and closes those that arrived.
func ReceiveFiles(conn *net.UnixConn, maxFiles int) ([]byte, []*os.File, error) {
	raw, err := conn.SyscallConn()
	if err != nil {
		return nil, nil, crex.From(err).
			Description(descReceive).
			Err()
	}
	var msg []byte
	var files []*os.File
	var receiveErr error
	err = raw.Read(func(fd uintptr) bool {
		msg, files, receiveErr = receiveMessage(int(fd), maxFiles)
		return !errors.Is(receiveErr, unix.EAGAIN)
	})
	if err != nil {
		return nil, nil, crex.From(crex.Explain(err)).
			Description(descReceive).
			Err()
	}
	return msg, files, receiveErr
}

// Takes the next message from the socket fd, whole, with up to maxFiles
// descriptors.
func receiveMessage(fd, maxFiles int) ([]byte, []*os.File, error) {
	size, err := peekSize(fd)
	if err != nil {
		return nil, nil, describeReceive(err)
	}
	msg := make([]byte, size)
	var controlData []byte
	if maxFiles > 0 {
		controlData = make([]byte, unix.CmsgSpace(maxFiles*descriptorSize))
	}
	n, controlN, flags, err := receiveRetrying(fd, msg, controlData)
	if err != nil {
		return nil, nil, describeReceive(err)
	}
	files, err := filesOf(controlData[:controlN])
	if err != nil {
		return nil, nil, err
	}
	// Control data is padded, so room for maxFiles descriptors can hold one
	// more without the kernel marking the message as cut short.
	if flags&unix.MSG_CTRUNC != 0 || len(files) > maxFiles {
		xos.CloseAll(files)
		return nil, nil, crex.Fail(ErrInvalidMessage).
			Description(descReceive).
			Reason("the message carries more than %d descriptors", crex.Safe(maxFiles)).
			Err()
	}
	if n == 0 && len(files) == 0 {
		return nil, nil, io.EOF
	}
	return msg[:n], files, nil
}

// Describes a failure of the kernel to receive a message, and leaves EAGAIN
// as it is, so the caller waits for the next message.
func describeReceive(err error) error {
	if errors.Is(err, unix.EAGAIN) {
		return err
	}
	return crex.From(crex.Explain(err)).
		Description(descReceive).
		Err()
}

// Returns the next message's size on the socket fd without taking it, trying
// again when a signal interrupts the call.
func peekSize(fd int) (int, error) {
	for {
		n, _, err := unix.Recvfrom(fd, nil, unix.MSG_PEEK|unix.MSG_TRUNC)
		if !errors.Is(err, unix.EINTR) {
			return n, err
		}
	}
}

// Takes the next message and its control data from the socket fd, with its
// descriptors closed on exec, trying again when a signal interrupts the call.
func receiveRetrying(fd int, msg, controlData []byte) (int, int, int, error) {
	for {
		n, controlN, flags, _, err := unix.Recvmsg(fd, msg, controlData, unix.MSG_CMSG_CLOEXEC)
		if !errors.Is(err, unix.EINTR) {
			return n, controlN, flags, err
		}
	}
}

// Returns the files whose descriptors the control data carries.
func filesOf(controlData []byte) ([]*os.File, error) {
	if len(controlData) == 0 {
		return nil, nil
	}
	msgs, err := unix.ParseSocketControlMessage(controlData)
	if err != nil {
		return nil, crex.From(crex.Explain(err)).
			Description(descReceive).
			Reason("the message's control data could not be read").
			Err()
	}
	var files []*os.File
	for i := range msgs {
		fds, err := unix.ParseUnixRights(&msgs[i])
		if err != nil {
			continue
		}
		for _, fd := range fds {
			files = append(files, os.NewFile(uintptr(fd), "descriptor"))
		}
	}
	return files, nil
}
