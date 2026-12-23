package bundle

import "github.com/cruciblehq/crux/crex"

var (
	ErrInvalidPlan           = crex.New("invalid plan")
	ErrInvalidService        = crex.New("invalid service")
	ErrInvalidInfrastructure = crex.New("invalid infrastructure")
	ErrInvalidCompute        = crex.New("invalid compute")
	ErrInvalidReplica        = crex.New("invalid replica")
	ErrInvalidReplicaID      = crex.New("invalid replica id")
	ErrInvalidSlice          = crex.New("invalid slice")
	ErrInvalidSliceID        = crex.New("invalid slice id")
	ErrInvalidWorker         = crex.New("invalid worker")
	ErrInvalidWorkerName     = crex.New("invalid worker name")
	ErrInvalidBlueprintID    = crex.New("invalid blueprint identifier")
)
