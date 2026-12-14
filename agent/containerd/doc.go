// Package containerd is the agent, implemented on containerd.
//
// [Agent] implements the Agent interface of package agent. It stores images
// in containerd, named by the digest of their manifest, creates and keeps
// containers from them, and creates, starts, and stops blueprints. It also
// removes what an earlier run left behind.
package containerd
