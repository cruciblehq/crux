// Package netns creates and removes network namespaces that no process holds,
// and changes and lists their links, addresses, and routes.
//
// A network namespace normally lasts only as long as a process runs in it. A
// namespace created with this package is held by a bind mount of a file onto
// a path instead, so it exists before any process joins it and until [Remove]
// unmounts it. Processes join it by that path, such as a container whose OCI
// specification names it. A new namespace has only loopback, which is down
// until [EnableLoopback] brings it up.
//
// The directory that holds the namespaces is reset with [ResetDir] before use.
// It becomes a shared mount, so a namespace removed there is also removed from
// the mount namespaces of containers, which start as copies of the instance's
// mounts, and the namespaces an earlier user left in it are removed.
//
// A [Conn] changes and lists one namespace's links, addresses, and routes
// through the kernel's routing netlink. [Dial] connects to a namespace
// mounted at a path, and [DialCurrent] to the caller's.
//
// Only Linux has network namespaces. On other systems every operation fails
// with [ErrUnsupportedPlatform].
package netns
