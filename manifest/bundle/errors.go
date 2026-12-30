package bundle

import "github.com/cruciblehq/crux/crex"

var (
	ErrInvalidPlan           = crex.New("invalid plan")
	ErrInvalidService        = crex.New("invalid service")
	ErrInvalidBinding        = crex.New("invalid binding")
	ErrInvalidInfrastructure = crex.New("invalid infrastructure")
	ErrInvalidCompute        = crex.New("invalid compute")
	ErrInvalidReplica        = crex.New("invalid replica")
	ErrInvalidReplicaID      = crex.New("invalid replica ID")
	ErrInvalidSlice          = crex.New("invalid slice")
	ErrInvalidSliceID        = crex.New("invalid slice ID")
	ErrInvalidWorker         = crex.New("invalid worker")
	ErrInvalidWorkerName     = crex.New("invalid worker name")
	ErrInvalidProfile        = crex.New("invalid profile")
	ErrInvalidBlueprintID    = crex.New("invalid blueprint identifier")
)
