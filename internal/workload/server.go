package workload

import (
	"crypto/rand"
	"os"
	"path/filepath"

	"github.com/cruciblehq/crux/spec/manifest"
	"github.com/cruciblehq/crux/spec/workload"
	"github.com/cruciblehq/crux/utils/crex"
	"github.com/cruciblehq/crux/utils/file"
)

// Description of errors from [NewServer].
const descCreateServer = "cannot create the workload server"

// The server of the workload protocol on the instance.
//
// The socket of each worker lives in a directory of its own under dir. Sockets
// do not outlive the agent, so whatever an earlier run left in dir is removed
// when the server is created.
type Server struct {
	dir string // Directory that holds the directory of each socket.
}

// Creates the server, with the sockets of the workers under dir.
//
// dir is created again, empty, and reachable only by the current user.
func NewServer(dir string) (*Server, error) {
	if err := os.RemoveAll(dir); err != nil {
		return nil, crex.From(crex.Explain(err)).
			Description(descCreateServer).
			Reason("the directory %s could not be emptied", dir).
			Err()
	}
	if err := os.MkdirAll(dir, file.OwnerDirMode); err != nil {
		return nil, crex.From(crex.Explain(err)).
			Description(descCreateServer).
			Reason("the directory %s could not be created", dir).
			Err()
	}
	return &Server{dir: dir}, nil
}

// Returns the directory that holds the directory of each socket.
func (s *Server) Dir() string {
	return s.dir
}

// Opens a socket for the worker of replica in blueprint id, and starts the
// companion that serves it.
//
// cgroupPath is the cgroup of the worker, as a path from the root of the
// cgroup hierarchy, and holds a cgroup for each container of the worker. The
// companion runs in a cgroup of its own below it, and answers only processes
// in the other cgroups below it.
func (s *Server) Open(id manifest.BlueprintID, replica manifest.Replica, worker manifest.Worker, cgroupPath string) (*Socket, error) {
	a := assignment{
		Identity: workload.Identity{
			Blueprint: id,
			Service:   replica.Service,
			Replica:   replica.ID,
			Worker:    worker.Name,
		},
		Cgroup: cgroupPath,
	}
	return openSocket(filepath.Join(s.dir, rand.Text()), a)
}
