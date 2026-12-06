package workload

import (
	"crypto/rand"
	"os"
	"path/filepath"

	"github.com/cruciblehq/spec/manifest"
	"github.com/cruciblehq/spec/workload"
	"github.com/cruciblehq/utils-go/crex"
	"github.com/cruciblehq/utils-go/file"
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

// Opens a socket for the worker of replica in blueprint id, and serves it
// until [Socket.Close].
//
// cgroup returns the cgroup v2 path of the worker's current container, or ""
// when the worker has no container.
func (s *Server) Open(id manifest.BlueprintID, replica manifest.Replica, worker manifest.Worker, cgroup func() string) (*Socket, error) {
	identity := workload.Identity{
		Blueprint: id,
		Service:   replica.Service,
		Replica:   replica.ID,
		Worker:    worker.Name,
	}
	return openSocket(filepath.Join(s.dir, rand.Text()), identity, cgroup)
}
