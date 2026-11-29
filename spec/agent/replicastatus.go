package agent

// State of one replica on the instance.
type ReplicaStatus struct {
	ID      string         `codec:"id"`      // ID of the replica.
	Service string         `codec:"service"` // ID of the service the replica runs.
	Slice   string         `codec:"slice"`   // ID of the slice the replica runs in.
	Workers []WorkerStatus `codec:"workers"` // State of each worker, in the order the replica declares them.
}
