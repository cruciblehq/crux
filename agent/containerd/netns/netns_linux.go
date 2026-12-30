//go:build linux

package netns

import (
	"errors"
	"io/fs"
	"net"
	"net/netip"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/xos"
)

// Descriptions of errors for functions implemented in this package.
const (
	descReset             = "failed to reset the directory of network namespaces"
	descCreate            = "failed to create a network namespace"
	descWriteSysctl       = "failed to change a network namespace's setting"
	descEnableForwarding  = "failed to turn on IPv6 forwarding"
	descDisableForwarding = "failed to turn off IPv6 forwarding"
	descDelete            = "failed to delete a network namespace"
	descListen            = "failed to listen in a network namespace"
)

// Directory below [sysctlDir] with a folder of IPv6 settings for each link.
// It also has the folders [allLinks], which applies to every link, and
// "default", which new links start from.
const ipv6ConfDir = "net/ipv6/conf"

// Folder of [ipv6ConfDir] whose settings apply to every link at once.
const allLinks = "all"

// The IPv6 settings this package changes, and the values it writes to them.
const (
	settingForwarding       = "forwarding" // Whether the link forwards packets.
	settingAcceptRA         = "accept_ra"  // Whether the link takes router advertisements.
	forwardingOn            = "1"          // Turns forwarding on.
	forwardingOff           = "0"          // Turns forwarding off.
	acceptRA                = "1"          // Takes router advertisements, but only while forwarding is off.
	acceptRAWhileForwarding = "2"          // Takes router advertisements even while forwarding is on.
)

// The calling thread's network namespace, as a file.
const threadNamespace = "/proc/thread-self/ns/net"

// Go's names for TCP and UDP over IPv4 and IPv6 ([net.Listen]).
const (
	networkTCP = "tcp"
	networkUDP = "udp"
)

// Directory of the kernel's settings. The settings below its net directory
// are those of the calling thread's network namespace.
const sysctlDir = "/proc/sys"

// Name of the loopback interface, which every network namespace has.
const loopback = "lo"

// Reason of a failure to open a network namespace, with %s for its path.
const reasonOpenNamespace = "the namespace at %s could not be opened"

// Makes dir an empty directory of network namespaces: creates it if it is
// missing, makes it a shared mount point, and deletes every namespace in it.
func ResetDir(dir string) error {
	if err := shareDir(dir); err != nil {
		return err
	}
	return DeleteAll(dir)
}

// Creates dir if it is missing, reachable only by the current user, and makes
// it a mount point with shared propagation.
//
// A mount namespace made from the instance's copies every mount in dir. With
// shared propagation, unmounting a namespace in dir unmounts those copies too,
// so a deleted namespace is not kept alive by a container's copy. Sharing a
// directory again does nothing more.
func shareDir(dir string) error {
	if err := os.MkdirAll(dir, xos.OwnerDirMode); err != nil {
		return crex.From(crex.Explain(err)).
			Description(descReset).
			Detail("directory", dir).
			Err()
	}
	err := unix.Mount("", dir, "", unix.MS_SHARED|unix.MS_REC, "")
	if errors.Is(err, unix.EINVAL) {
		err = shareSelf(dir)
	}
	if err != nil {
		return crex.From(crex.Explain(err)).
			Description(descReset).
			Reason("%s could not be made a shared mount", dir).
			Err()
	}
	return nil
}

// Mounts dir, which is not a mount point, onto itself, and makes that mount
// shared in a peer group of its own.
//
// A bind mount joins the peer group of the mount it is made in, such as /run,
// which systemd makes shared. Each namespace mounted in dir would then appear
// twice, once in dir and once below that mount. Making the mount private first
// takes it out of that group, so sharing it starts a new one.
func shareSelf(dir string) error {
	if err := unix.Mount(dir, dir, "", unix.MS_BIND|unix.MS_REC, ""); err != nil {
		return err
	}
	if err := unix.Mount("", dir, "", unix.MS_PRIVATE|unix.MS_REC, ""); err != nil {
		return err
	}
	return unix.Mount("", dir, "", unix.MS_SHARED|unix.MS_REC, "")
}

// Creates a network namespace, held by a bind mount at path, a file that must
// not exist, with loopback down.
//
// The namespace is created on a thread of its own ([onThread]), so no other
// code runs in it. Nothing is left at path when creating fails.
func Create(path string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_RDONLY, 0o444)
	if err != nil {
		return crex.From(crex.Explain(err)).
			Description(descCreate).
			Reason("file %s could not be created", path).
			Err()
	}
	if err := f.Close(); err != nil {
		return crex.From(crex.Explain(err)).
			Description(descCreate).
			Detail("path", path).
			Err()
	}
	err = onThread(descCreate, func() error {
		return enter(path)
	})
	if err != nil {
		_ = os.Remove(path)
		return err
	}
	return nil
}

// Brings loopback up in the network namespace mounted at path.
func EnableLoopback(path string) error {
	c, err := Dial(path)
	if err != nil {
		return err
	}
	defer c.Close()
	return c.SetUp(loopback)
}

// Writes value to the setting name of the network namespace mounted at path.
//
// name is the setting's path below /proc/sys, such as
// "net/ipv4/ip_unprivileged_port_start".
func WriteSysctl(path, name, value string) error {
	return onThread(descWriteSysctl, func() error {
		if err := join(descWriteSysctl, path); err != nil {
			return err
		}
		return writeSysctl(name, value)
	})
}

// Opens a UDP socket bound to address in the network namespace mounted at path.
//
// A socket belongs to the namespace it was created in for as long as it lives,
// wherever the process that holds it runs. So the socket is created on a thread
// that joins the namespace for that moment ([onThread]), and serves that
// namespace's traffic afterwards.
func ListenUDP(path string, address netip.AddrPort) (*net.UDPConn, error) {
	var conn *net.UDPConn
	err := onThread(descListen, func() error {
		if err := join(descListen, path); err != nil {
			return err
		}
		c, err := net.ListenUDP(networkUDP, net.UDPAddrFromAddrPort(address))
		if err != nil {
			return crex.From(crex.Explain(err)).
				Description(descListen).
				Reason("UDP address %s could not be bound", address).
				Err()
		}
		conn = c
		return nil
	})
	return conn, err
}

// Opens a TCP socket listening at address in the network namespace mounted at
// path, which serves that namespace as [ListenUDP] describes.
func ListenTCP(path string, address netip.AddrPort) (*net.TCPListener, error) {
	var listener *net.TCPListener
	err := onThread(descListen, func() error {
		if err := join(descListen, path); err != nil {
			return err
		}
		l, err := net.ListenTCP(networkTCP, net.TCPAddrFromAddrPort(address))
		if err != nil {
			return crex.From(crex.Explain(err)).
				Description(descListen).
				Reason("TCP address %s could not be listened on", address).
				Err()
		}
		listener = l
		return nil
	})
	return listener, err
}

// Writes value to the setting name of the calling thread's network namespace.
func writeSysctl(name, value string) error {
	if err := os.WriteFile(filepath.Join(sysctlDir, name), []byte(value), 0); err != nil {
		return crex.From(crex.Explain(err)).
			Description(descWriteSysctl).
			Reason("setting %s could not be written", name).
			Err()
	}
	return nil
}

// Turns on IPv6 forwarding in the calling thread's network namespace.
//
// Turning forwarding on has a side effect: a link stops accepting router
// advertisements, which is how many networks give a machine its IPv6 routes.
// To keep them, every link that accepts router advertisements now, and the
// default for links created later, is first told to keep accepting them while
// forwarding.
func EnableForwarding() error {
	entries, err := os.ReadDir(filepath.Join(sysctlDir, ipv6ConfDir))
	if err != nil {
		return crex.From(crex.Explain(err)).
			Description(descEnableForwarding).
			Reason("the links' IPv6 settings could not be listed").
			Err()
	}
	for _, e := range entries {
		if e.Name() == allLinks {
			continue
		}
		if err := keepRouterAdvertisements(e.Name()); err != nil {
			return crex.From(err).
				Description(descEnableForwarding).
				Err()
		}
	}
	if err := writeSysctl(path.Join(ipv6ConfDir, allLinks, settingForwarding), forwardingOn); err != nil {
		return crex.From(err).
			Description(descEnableForwarding).
			Err()
	}
	return nil
}

// Turns off IPv6 forwarding in the calling thread's network namespace.
//
// Links that [EnableForwarding] told to keep accepting router advertisements
// keep doing so, which is what they did before forwarding was on.
func DisableForwarding() error {
	if err := writeSysctl(path.Join(ipv6ConfDir, allLinks, settingForwarding), forwardingOff); err != nil {
		return crex.From(err).
			Description(descDisableForwarding).
			Err()
	}
	return nil
}

// Tells a link that accepts router advertisements to keep accepting them
// once forwarding is on. Links that don't accept them are left as they are.
//
// link is the link's folder name below [ipv6ConfDir]. A link that has gone
// away since the folders were listed is skipped.
func keepRouterAdvertisements(link string) error {
	name := path.Join(ipv6ConfDir, link, settingAcceptRA)
	value, err := os.ReadFile(filepath.Join(sysctlDir, name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return crex.From(crex.Explain(err)).
			Reason("setting %s could not be read", name).
			Err()
	}
	if strings.TrimSpace(string(value)) != acceptRA {
		return nil
	}
	return writeSysctl(name, acceptRAWhileForwarding)
}

// Runs fn on a thread locked to a goroutine of its own, then moves the thread
// back to its own network namespace, whichever namespace fn moved it into.
//
// Unlocks the thread only when it is back in its own namespace. A thread that
// cannot move back stays locked, so no other goroutine runs on it once this
// one ends. Failures are described with desc.
func onThread(desc string, fn func() error) error {
	errs := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		errs <- returning(desc, fn)
	}()
	return <-errs
}

// Runs fn on the calling thread, which must be locked, and moves the thread
// back to its own namespace, as [onThread] describes.
func returning(desc string, fn func() error) error {
	own, err := unix.Open(threadNamespace, unix.O_RDONLY|unix.O_CLOEXEC, 0)
	if err != nil {
		return crex.From(crex.Explain(err)).
			Description(desc).
			Reason("the thread's namespace could not be opened").
			Err()
	}
	defer unix.Close(own)
	err = fn()
	if backErr := unix.Setns(own, unix.CLONE_NEWNET); backErr != nil {
		backErr = crex.From(crex.Explain(backErr)).
			Description(desc).
			Reason("the thread could not move back to its own namespace").
			Err()
		return errors.Join(err, backErr)
	}
	runtime.UnlockOSThread()
	return err
}

// Moves the calling thread into the network namespace mounted at path, and
// describes its failures with desc.
func join(desc, path string) error {
	fd, err := openNamespace(desc, path)
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	if err := unix.Setns(fd, unix.CLONE_NEWNET); err != nil {
		return crex.From(crex.Explain(err)).
			Description(desc).
			Reason("the namespace at %s could not be joined", path).
			Err()
	}
	return nil
}

// Moves the calling thread into a new network namespace, and mounts the
// namespace at path.
func enter(path string) error {
	if err := unix.Unshare(unix.CLONE_NEWNET); err != nil {
		return crex.From(crex.Explain(err)).
			Description(descCreate).
			Reason("the namespace could not be created").
			Err()
	}
	if err := unix.Mount(threadNamespace, path, "", unix.MS_BIND, ""); err != nil {
		return crex.From(crex.Explain(err)).
			Description(descCreate).
			Reason("the namespace could not be mounted at %s", path).
			Err()
	}
	return nil
}

// Deletes the network namespace mounted at path.
//
// The kernel frees the namespace once no process runs in it. A path with
// nothing mounted, or with no file, is not an error.
func Delete(path string) error {
	err := unix.Unmount(path, unix.MNT_DETACH)
	if err != nil && !errors.Is(err, unix.EINVAL) && !errors.Is(err, unix.ENOENT) {
		return crex.From(crex.Explain(err)).
			Description(descDelete).
			Reason("the namespace at %s could not be unmounted", path).
			Err()
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return crex.From(crex.Explain(err)).
			Description(descDelete).
			Reason("file %s could not be removed", path).
			Err()
	}
	return nil
}

// Deletes every network namespace in dir, as [Delete] does.
func DeleteAll(dir string) error {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return crex.From(crex.Explain(err)).
			Description(descDelete).
			Reason("directory %s could not be read", dir).
			Err()
	}
	var errs []error
	for _, e := range entries {
		errs = append(errs, Delete(filepath.Join(dir, e.Name())))
	}
	return errors.Join(errs...)
}
