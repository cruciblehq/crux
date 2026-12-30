// Package netns creates and deletes network namespaces that no process holds,
// and changes and lists their links, addresses, and routes.
//
// A network namespace normally lasts only as long as a process runs in it. A
// namespace created with this package is held by a bind mount of a file onto
// a path instead, so it exists before any process joins it and until [Delete]
// unmounts it. Processes join it by that path, such as a container whose OCI
// specification names it. A new namespace has only loopback, which is down
// until [EnableLoopback] brings it up.
//
// The directory that holds the namespaces is reset with [ResetDir] before use.
// It becomes a shared mount, so a namespace deleted there is also unmounted from
// containers' mount namespaces, which start as copies of the instance's mounts,
// and the namespaces an earlier user left in it are deleted.
//
// A [Conn] changes and lists one namespace's links, addresses, and routes
// through the kernel's routing netlink. [Dial] connects to a namespace
// mounted at a path, and [DialCurrent] to the caller's.
//
// [Conn.AddLinkToNamespace] joins a container's namespace to the instance with
// a link, and the instance's firewall closes off every such link except for the
// connections [WriteFirewall] lets through.
//
// Only Linux has network namespaces. On other systems every operation fails
// with [ErrUnsupportedPlatform].
package netns
