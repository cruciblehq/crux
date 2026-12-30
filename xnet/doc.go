// Package xnet extends [net] with socket helpers.
//
// Go's net package covers the common uses of sockets, but leaves out several
// that a program needs when it works closely with the kernel or with other
// processes on the same machine. This package fills those gaps. It knows
// nothing about the programs that use it.
//
// Unix sockets can carry open files from one process to another. [SendFiles]
// sends a message with files attached, over any Unix socket, including a
// connected datagram socket, where the net package refuses them. [ReceiveFiles]
// receives a message whole, however long it is, with the files attached to it.
// They arrive closed on exec, so no program the process starts inherits them
// by accident.
//
// A process can also get sockets from the one that started it, as open
// descriptors. [FileUnixConn] takes a Unix socket from such a descriptor,
// after asking the kernel that it is a Unix socket of the expected type
// ([SocketType]). [SystemdListeners] takes the listening sockets systemd
// opens for the services it starts (socket activation). [Pair] opens two
// connected Unix sockets, one of which can be handed to a new process.
// [ListenUnix] listens on a Unix socket file and sets its mode, which decides
// who may connect.
//
// A server can ask who is at the other end of a Unix socket connection.
// [PeerPidfd] gives a pidfd of the process that opened it, which keeps
// naming that process after it exits, and [PeerPid] gives its process
// ID where the kernel has no pidfd to give.
//
// [Unreachable] tells whether a failure to connect means nothing could be
// reached yet, such as while a machine boots, so the caller may try again.
//
// Unix sockets with files, socket pairs, and peers work only on Linux. On
// other systems those functions fail with [ErrUnsupportedPlatform].
package xnet
